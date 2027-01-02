package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"nodepulse/internal/alert"
	"nodepulse/internal/checks"
	"nodepulse/internal/store"
)

// Runner schedules one goroutine per active monitor.
type Runner struct {
	st        *store.Store
	checker   *checks.Checker
	notify    func(alert.Message)
	broadcast func(string, any)

	mu   sync.Mutex
	jobs map[string]*job
}

type job struct {
	cancel  context.CancelFunc
	done    chan struct{}
	trigger chan struct{}
}

type MonitorView struct {
	store.Monitor
	Uptime *float64 `json:"uptime"`
}

func (r *Runner) view(m store.Monitor) MonitorView {
	up, err := r.st.Uptime(m.ID, daysAgo(30))
	if err != nil {
		slog.Error("computing availability", "error", err)
	}
	return MonitorView{m, up}
}

func (r *Runner) StartAll() error {
	list, err := r.st.Monitors()
	if err != nil {
		return err
	}
	for _, m := range list {
		if !m.Paused {
			// spread the first checks so a restart does not fire them all at once
			r.start(m, rand.N(5*time.Second))
		}
	}
	return nil
}

func (r *Runner) start(m store.Monitor, delay time.Duration) {
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{cancel: cancel, done: make(chan struct{}), trigger: make(chan struct{}, 1)}
	r.mu.Lock()
	r.jobs[m.ID] = j
	r.mu.Unlock()
	go func() {
		defer close(j.done)
		timer := time.NewTimer(delay)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
			case <-j.trigger:
				timer.Stop()
			}
			r.check(ctx, &m)
			next := time.Duration(m.Interval) * time.Second
			if m.Failures > 0 && m.Status != alert.Down { // confirm a fresh failure quickly
				next = min(next, 15*time.Second)
			}
			timer.Reset(next)
		}
	}()
}

// Stop waits until a running check is finished, so nothing writes afterwards.
func (r *Runner) Stop(id string) {
	r.mu.Lock()
	j := r.jobs[id]
	delete(r.jobs, id)
	r.mu.Unlock()
	if j != nil {
		j.cancel()
		<-j.done
	}
}

func (r *Runner) StopAll() {
	r.mu.Lock()
	ids := make([]string, 0, len(r.jobs))
	for id, j := range r.jobs {
		j.cancel()
		ids = append(ids, id)
	}
	r.mu.Unlock()
	for _, id := range ids {
		r.Stop(id)
	}
}

// Trigger runs a check immediately; it reports false for a paused monitor.
func (r *Runner) Trigger(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	j := r.jobs[id]
	if j == nil {
		return false
	}
	select {
	case j.trigger <- struct{}{}:
	default:
	}
	return true
}

func (r *Runner) check(ctx context.Context, m *store.Monitor) {
	cctx, cancel := context.WithTimeout(ctx, time.Duration(m.Timeout)*time.Second)
	res := r.checker.Run(cctx, checks.Spec{Kind: m.Kind, Target: m.Target, Expected: m.Expected, Keyword: m.Keyword})
	cancel()
	if ctx.Err() != nil {
		return // stopped or edited while the check was running
	}
	now := time.Now()
	certLeft := time.Until(res.CertExpires)
	certWarn := res.OK && !res.CertExpires.IsZero() && certLeft < time.Duration(m.CertDays)*24*time.Hour

	next, events := alert.Next(alert.State{Status: m.Status, Failures: m.Failures, CertNotified: m.CertNotified}, res.OK, certWarn, m.Retries)
	m.Status, m.Failures, m.CertNotified = next.Status, next.Failures, next.CertNotified
	m.LastCheck, m.Latency, m.Error = now.Unix(), res.Latency.Milliseconds(), res.Error
	if !res.CertExpires.IsZero() {
		m.CertExpires = res.CertExpires.Unix()
	}
	if res.OK {
		m.Info, _ = json.Marshal(res.Info)
	}
	for _, err := range []error{
		r.st.SaveMonitor(*m),
		r.st.AddCheck(m.ID, m.LastCheck, res.OK, m.Latency),
		r.st.AddDaily(m.ID, now.Format(time.DateOnly), res.OK),
	} {
		if err != nil {
			slog.Error("saving the check", "monitor", m.Name, "error", err)
		}
	}
	for _, e := range events {
		switch e {
		case alert.WentDown:
			openIncident(r.st, "monitor", m.ID, m.Name, kindLabel(m.Kind), m.Error, now, r.notify)
			r.broadcast("incidents", nil)
		case alert.Recovered:
			closeIncident(r.st, m.ID, m.Name, kindLabel(m.Kind), now, r.notify)
			r.broadcast("incidents", nil)
		case alert.CertExpiring:
			r.notify(alert.Message{Title: "Certificate expires soon: " + m.Name, Body: fmt.Sprintf("Valid until %s, %s left.", res.CertExpires.Local().Format("2 Jan 2006 15:04"), formatDuration(certLeft)), Color: alert.ColorWarn, At: now})
		}
	}
	lat := float64(m.Latency)
	beat := store.Beat{T: m.LastCheck, OK: res.OK}
	if res.OK {
		beat.Latency = &lat
	}
	r.broadcast("monitor", map[string]any{"monitor": r.view(*m), "beat": beat})
}

func kindLabel(kind string) string {
	switch kind {
	case checks.KindTLS:
		return "Certificate"
	case checks.KindMinecraft:
		return "Minecraft server"
	}
	return "Website"
}

func openIncident(st *store.Store, kind, id, name, label, reason string, now time.Time, notify func(alert.Message)) {
	if err := st.OpenIncident(store.Incident{ID: randomID(), SubjectKind: kind, SubjectID: id, SubjectName: name, StartedAt: now.Unix(), Reason: reason}); err != nil {
		slog.Error("saving the incident", "error", err)
	}
	notify(alert.Message{Title: "Outage: " + name, Body: label + " is down: " + reason + ".", Color: alert.ColorDown, At: now})
}

func closeIncident(st *store.Store, id, name, label string, now time.Time, notify func(alert.Message)) {
	inc, err := st.CloseIncident(id, now.Unix())
	if err != nil {
		slog.Error("saving the incident", "error", err)
	}
	body := label + " is back up."
	if inc != nil {
		body = label + " is back up. The outage lasted " + formatDuration(time.Duration(inc.EndedAt-inc.StartedAt)*time.Second) + "."
	}
	notify(alert.Message{Title: "Recovered: " + name, Body: body, Color: alert.ColorUp, At: now})
}

// formatDuration formats with unit symbols, which need no plural forms.
func formatDuration(d time.Duration) string {
	s := int64(d.Round(time.Second).Seconds())
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", max(0, s))
	case s < 3600:
		return fmt.Sprintf("%d min %d s", s/60, s%60)
	case s < 86400:
		return fmt.Sprintf("%d h %d min", s/3600, s%3600/60)
	}
	return fmt.Sprintf("%d d %d h", s/86400, s%86400/3600)
}

func daysAgo(n int) string { return time.Now().AddDate(0, 0, -n+1).Format(time.DateOnly) }
