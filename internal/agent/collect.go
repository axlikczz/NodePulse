//go:build linux

// Package agent collects metrics from a Linux host and streams them to the server.
package agent

import (
	"bufio"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"nodepulse/internal/protocol"
)

// Collector reads /proc and /sys. Root is "/" on a bare host and the bind
// mount of the host filesystem (for example /host) inside a container.
type Collector struct {
	Root     string
	prevCPU  cpuTimes
	prevNet  netTotals
	prevTime time.Time
}

func (c *Collector) path(p string) string { return filepath.Join(c.Root, p) }

func (c *Collector) read(p string) string {
	b, err := os.ReadFile(c.path(p))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(strings.TrimRight(string(b), "\x00\n"))
}

// Host returns static facts about the machine.
func (c *Collector) Host() protocol.Host {
	h := protocol.Host{Arch: runtime.GOARCH, Hostname: c.read("etc/hostname"), Kernel: c.read("proc/sys/kernel/osrelease")}
	if h.Hostname == "" {
		h.Hostname, _ = os.Hostname()
	}
	for _, line := range strings.Split(c.read("etc/os-release"), "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			h.OS = strings.Trim(v, `"`)
		}
	}
	if h.OS == "" {
		h.OS = "Linux"
	}
	h.Model = c.read("sys/firmware/devicetree/base/model")
	for _, line := range strings.Split(c.read("proc/cpuinfo"), "\n") {
		k, v, _ := strings.Cut(line, ":")
		switch strings.TrimSpace(k) {
		case "processor":
			h.Cores++
		case "model name":
			if h.Model == "" {
				h.Model = strings.TrimSpace(v)
			}
		}
	}
	if h.Cores == 0 {
		h.Cores = runtime.NumCPU()
	}
	return h
}

// Prime takes the first CPU and network reading, so the next Sample has a delta.
func (c *Collector) Prime() {
	c.prevCPU = parseCPU(c.read("proc/stat"))
	c.prevNet = c.net()
	c.prevTime = time.Now()
}

// Sample reads the current state; CPU and network are averaged since the last call.
func (c *Collector) Sample() protocol.Metrics {
	now := time.Now()
	m := protocol.Metrics{TS: now.Unix(), Disks: c.disks(), Temp: c.temp()}

	cpu := parseCPU(c.read("proc/stat"))
	m.CPU = cpuPercent(c.prevCPU, cpu)
	c.prevCPU = cpu

	net := c.net()
	if secs := now.Sub(c.prevTime).Seconds(); secs > 0 {
		m.Rx = rate(c.prevNet.rx, net.rx, secs)
		m.Tx = rate(c.prevNet.tx, net.tx, secs)
	}
	c.prevNet, c.prevTime = net, now

	mem := parseMeminfo(c.read("proc/meminfo"))
	m.MemTotal, m.SwapTotal = mem["MemTotal"], mem["SwapTotal"]
	avail, ok := mem["MemAvailable"]
	if !ok {
		avail = mem["MemFree"] + mem["Buffers"] + mem["Cached"]
	}
	m.MemUsed = sub(m.MemTotal, avail)
	m.SwapUsed = sub(m.SwapTotal, mem["SwapFree"])

	if f := strings.Fields(c.read("proc/loadavg")); len(f) > 0 {
		m.Load1, _ = strconv.ParseFloat(f[0], 64)
	}
	if f := strings.Fields(c.read("proc/uptime")); len(f) > 0 {
		up, _ := strconv.ParseFloat(f[0], 64)
		m.Uptime = int64(up)
	}
	return m
}

func sub(a, b uint64) uint64 {
	if b > a {
		return 0
	}
	return a - b
}

// rate handles counter resets (reboot, interface re-creation) by reporting zero.
func rate(prev, cur uint64, secs float64) float64 {
	if cur < prev {
		return 0
	}
	return math.Round(float64(cur-prev) / secs)
}

type cpuTimes struct{ total, idle uint64 }

func parseCPU(s string) cpuTimes {
	line, _, _ := strings.Cut(s, "\n")
	f := strings.Fields(line)
	var t cpuTimes
	if len(f) < 5 || f[0] != "cpu" {
		return t
	}
	// guest time (fields 9 and 10) is already part of user and nice
	for i, v := range f[1:min(len(f), 9)] {
		n, _ := strconv.ParseUint(v, 10, 64)
		t.total += n
		if i == 3 || i == 4 {
			t.idle += n
		}
	}
	return t
}

func cpuPercent(a, b cpuTimes) float64 {
	if b.total <= a.total {
		return 0
	}
	total := float64(b.total - a.total)
	p := (total - float64(sub(b.idle, a.idle))) / total * 100
	return math.Round(max(0, min(100, p))*10) / 10
}

func parseMeminfo(s string) map[string]uint64 {
	out := map[string]uint64{}
	for _, line := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if f := strings.Fields(v); ok && len(f) > 0 {
			n, _ := strconv.ParseUint(f[0], 10, 64)
			out[k] = n * 1024
		}
	}
	return out
}

type netTotals struct{ rx, tx uint64 }

func (c *Collector) net() netTotals {
	// PID 1 lives in the host network namespace even when the agent does not.
	s := c.read("proc/1/net/dev")
	if s == "" {
		s = c.read("proc/net/dev")
	}
	ifaces := parseNetDev(s)
	var physical, other netTotals
	found := false
	for name, n := range ifaces {
		if name == "lo" {
			continue
		}
		if _, err := os.Stat(c.path("sys/class/net/" + name + "/device")); err == nil {
			found = true
			physical.rx += n.rx
			physical.tx += n.tx
		} else if !virtualIface(name) {
			other.rx += n.rx
			other.tx += n.tx
		}
	}
	if found {
		return physical
	}
	return other
}

func virtualIface(n string) bool {
	for _, p := range []string{"docker", "veth", "br-", "virbr", "cni", "flannel", "cali", "tun", "tap", "wg", "dummy", "ifb", "bond", "vlan"} {
		if strings.HasPrefix(n, p) {
			return true
		}
	}
	return false
}

func parseNetDev(s string) map[string]netTotals {
	out := map[string]netTotals{}
	for _, line := range strings.Split(s, "\n") {
		name, rest, ok := strings.Cut(line, ":")
		f := strings.Fields(rest)
		if !ok || len(f) < 9 {
			continue
		}
		rx, _ := strconv.ParseUint(f[0], 10, 64)
		tx, _ := strconv.ParseUint(f[8], 10, 64)
		out[strings.TrimSpace(name)] = netTotals{rx, tx}
	}
	return out
}

var diskFS = map[string]bool{"ext2": true, "ext3": true, "ext4": true, "xfs": true, "btrfs": true, "zfs": true, "f2fs": true, "jfs": true, "reiserfs": true, "ntfs": true, "ntfs3": true, "fuseblk": true, "exfat": true, "bcachefs": true}

type mount struct{ dev, path string }

// parseMounts keeps one entry (the shortest path) per real block device.
func parseMounts(s string) []mount {
	best := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || !diskFS[f[2]] {
			continue
		}
		p := unescapeMount(f[1])
		if cur, ok := best[f[0]]; !ok || len(p) < len(cur) {
			best[f[0]] = p
		}
	}
	out := make([]mount, 0, len(best))
	for d, p := range best {
		out = append(out, mount{d, p})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}

func unescapeMount(s string) string {
	return strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`).Replace(s)
}

func (c *Collector) disks() []protocol.Disk {
	s := c.read("proc/1/mounts")
	if s == "" {
		s = c.read("proc/mounts")
	}
	out := []protocol.Disk{}
	for _, m := range parseMounts(s) {
		var st syscall.Statfs_t
		if err := syscall.Statfs(c.path(m.path), &st); err != nil || st.Blocks == 0 {
			continue
		}
		bs := uint64(st.Bsize)
		used := (st.Blocks - st.Bfree) * bs
		// like df: root-reserved blocks are not counted as available capacity
		out = append(out, protocol.Disk{Mount: m.path, Used: used, Total: used + st.Bavail*bs})
	}
	return out
}

func (c *Collector) temp() *float64 {
	zones, _ := filepath.Glob(c.path("sys/class/thermal/thermal_zone*"))
	var fallback *float64
	for _, z := range zones {
		raw, err := os.ReadFile(filepath.Join(z, "temp"))
		if err != nil {
			continue
		}
		milli, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64)
		if err != nil || milli <= 0 || milli > 150000 {
			continue
		}
		t := math.Round(milli/100) / 10
		kind, _ := os.ReadFile(filepath.Join(z, "type"))
		k := strings.ToLower(string(kind))
		if strings.Contains(k, "cpu") || strings.Contains(k, "pkg") || strings.Contains(k, "soc") {
			return &t
		}
		if fallback == nil {
			fallback = &t
		}
	}
	return fallback
}
