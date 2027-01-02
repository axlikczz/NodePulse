//go:build linux

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"nodepulse/internal/protocol"
)

// roleLabel marks NodePulse's own containers, which must not be stopped from the UI.
const roleLabel = "nodepulse.role"

var containerID = regexp.MustCompile(`^[a-f0-9]{12,64}$`)

type Docker struct {
	hc   *http.Client
	mu   sync.Mutex
	prev map[string][2]uint64
}

func NewDocker(socket string) *Docker {
	return &Docker{
		prev: map[string][2]uint64{},
		hc: &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socket)
		}}},
	}
}

func (d *Docker) do(ctx context.Context, method, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, "http://docker"+path, nil)
	if err != nil {
		return err
	}
	res, err := d.hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	// 304 means the container already is in the requested state
	if res.StatusCode >= 400 {
		var e struct{ Message string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
		if e.Message == "" {
			e.Message = res.Status
		}
		return errors.New(e.Message)
	}
	if out == nil {
		_, _ = io.Copy(io.Discard, res.Body)
		return nil
	}
	return json.NewDecoder(res.Body).Decode(out)
}

func (d *Docker) Available(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	return d.do(ctx, "GET", "/_ping", nil) == nil
}

type apiContainer struct {
	ID     string `json:"Id"`
	Names  []string
	Image  string
	State  string
	Status string
	Labels map[string]string
	Ports  []struct {
		PrivatePort, PublicPort int
		Type                    string
	}
}

type apiStats struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs  int    `json:"online_cpus"`
	} `json:"cpu_stats"`
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
}

func (d *Docker) list(ctx context.Context) ([]apiContainer, error) {
	var raw []apiContainer
	err := d.do(ctx, "GET", "/containers/json?all=1", &raw)
	return raw, err
}

// Containers lists every container with its current resource usage.
func (d *Docker) Containers(ctx context.Context) ([]protocol.Container, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	raw, err := d.list(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.Container, len(raw))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, r := range raw {
		out[i] = convert(r)
		if r.State != "running" {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var s apiStats
			if d.do(ctx, "GET", "/containers/"+r.ID+"/stats?stream=false&one-shot=true", &s) == nil {
				out[i].CPU = d.cpu(r.ID, s)
				out[i].MemUsed = sub(s.MemoryStats.Usage, s.MemoryStats.Stats["inactive_file"])
				out[i].MemLimit = s.MemoryStats.Limit
			}
		}()
	}
	wg.Wait()
	d.forget(raw)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func convert(r apiContainer) protocol.Container {
	c := protocol.Container{ID: r.ID, Image: r.Image, State: r.State, Ports: []string{}, Protected: r.Labels[roleLabel] != ""}
	if len(r.Names) > 0 {
		c.Name = strings.TrimPrefix(r.Names[0], "/")
	}
	switch {
	case strings.Contains(r.Status, "(unhealthy)"):
		c.Health = "unhealthy"
	case strings.Contains(r.Status, "(healthy)"):
		c.Health = "healthy"
	case strings.Contains(r.Status, "health: starting"):
		c.Health = "starting"
	}
	seen := map[string]bool{}
	for _, p := range r.Ports {
		if p.PublicPort == 0 {
			continue
		}
		s := fmt.Sprintf("%d:%d", p.PublicPort, p.PrivatePort)
		if p.Type == "udp" {
			s += "/udp"
		}
		if !seen[s] {
			seen[s] = true
			c.Ports = append(c.Ports, s)
		}
	}
	sort.Strings(c.Ports)
	return c
}

func (d *Docker) cpu(id string, s apiStats) float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	prev, ok := d.prev[id]
	cur := [2]uint64{s.CPUStats.CPUUsage.TotalUsage, s.CPUStats.SystemUsage}
	d.prev[id] = cur
	if !ok || cur[0] < prev[0] || cur[1] <= prev[1] {
		return 0
	}
	p := float64(cur[0]-prev[0]) / float64(cur[1]-prev[1]) * float64(max(1, s.CPUStats.OnlineCPUs)) * 100
	return math.Round(p*10) / 10
}

func (d *Docker) forget(live []apiContainer) {
	d.mu.Lock()
	defer d.mu.Unlock()
	keep := map[string]bool{}
	for _, c := range live {
		keep[c.ID] = c.State == "running"
	}
	for id := range d.prev {
		if !keep[id] {
			delete(d.prev, id)
		}
	}
}

// Action starts, stops or restarts a container.
func (d *Docker) Action(ctx context.Context, id, action string) error {
	if !protocol.ValidAction(action) || !containerID.MatchString(id) {
		return errors.New("invalid command")
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	raw, err := d.list(ctx)
	if err != nil {
		return err
	}
	for _, c := range raw {
		if c.ID == id {
			if c.Labels[roleLabel] != "" {
				return errors.New("NodePulse's own containers cannot be controlled from here")
			}
			return d.do(ctx, "POST", "/containers/"+id+"/"+action, nil)
		}
	}
	return errors.New("the container no longer exists")
}
