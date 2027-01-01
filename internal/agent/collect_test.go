//go:build linux

package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCPU(t *testing.T) {
	a := parseCPU("cpu  100 0 100 800 0 0 0 0 50 0\ncpu0 1 2 3")
	b := parseCPU("cpu  150 0 150 850 50 0 0 0 90 0\n")
	if p := cpuPercent(a, b); p != 50 {
		t.Fatal(p)
	}
	if cpuPercent(b, a) != 0 || cpuPercent(b, b) != 0 {
		t.Fatal("a counter reset must not produce a value")
	}
}

func TestRateReset(t *testing.T) {
	if rate(1000, 4000, 3) != 1000 || rate(4000, 10, 3) != 0 {
		t.Fatal("rate")
	}
}

func TestMounts(t *testing.T) {
	m := parseMounts("/dev/sda1 /var/lib/docker ext4 rw 0 0\n/dev/sda1 / ext4 rw 0 0\ntmpfs /run tmpfs rw 0 0\n/dev/sdb1 /mnt/my\\040disk xfs rw 0 0\noverlay /x overlay rw 0 0\n")
	if len(m) != 2 || m[0].path != "/" || m[1].path != "/mnt/my disk" {
		t.Fatalf("%+v", m)
	}
}

func write(t *testing.T, root, p, s string) {
	t.Helper()
	f := filepath.Join(root, p)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRaspberryPiTree(t *testing.T) {
	root := t.TempDir()
	write(t, root, "etc/hostname", "malina\n")
	write(t, root, "etc/os-release", "NAME=x\nPRETTY_NAME=\"Debian GNU/Linux 13 (trixie)\"\n")
	write(t, root, "proc/cpuinfo", "processor\t: 0\n\nprocessor\t: 1\n")
	write(t, root, "sys/firmware/devicetree/base/model", "Raspberry Pi 5 Model B Rev 1.0\x00")
	write(t, root, "sys/class/thermal/thermal_zone0/temp", "48312\n")
	write(t, root, "sys/class/thermal/thermal_zone0/type", "cpu-thermal\n")
	write(t, root, "sys/class/net/eth0/device/x", "")
	write(t, root, "proc/1/net/dev", "Inter-|\n face |\n  eth0: 1000 1 0 0 0 0 0 0 500 1 0 0 0 0 0 0\n docker0: 9 1 0 0 0 0 0 0 9 1 0 0 0 0 0 0\n    lo: 7 1 0 0 0 0 0 0 7 1 0 0 0 0 0 0\n")
	write(t, root, "proc/meminfo", "MemTotal: 8000 kB\nMemFree: 1000 kB\nMemAvailable: 6000 kB\nSwapTotal: 100 kB\nSwapFree: 100 kB\n")
	write(t, root, "proc/uptime", "90061.50 1.0\n")
	write(t, root, "proc/loadavg", "0.42 0.1 0.1 1/2 3\n")
	c := &Collector{Root: root}
	h := c.Host()
	if h.Hostname != "malina" || h.Cores != 2 || h.Model != "Raspberry Pi 5 Model B Rev 1.0" || h.OS != "Debian GNU/Linux 13 (trixie)" {
		t.Fatalf("%+v", h)
	}
	if n := c.net(); n.rx != 1000 || n.tx != 500 {
		t.Fatalf("%+v", n)
	}
	m := c.Sample()
	if m.MemUsed != 2000*1024 || m.SwapUsed != 0 || m.Uptime != 90061 || m.Load1 != 0.42 || m.Temp == nil || *m.Temp != 48.3 {
		t.Fatalf("%+v", m)
	}
}
