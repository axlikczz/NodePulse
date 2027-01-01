package server

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"nodepulse/internal/alert"
	"nodepulse/internal/protocol"
)

// diskRelief is how many points below the limit a disk must drop before it
// counts as free again, so usage hovering around the limit does not spam.
const diskRelief = 5

func fullDisksKey(id string) string { return "full_disks:" + id }

// checkDisks compares a sample with the limit and returns the mounts that are
// over it now, together with messages about the ones that changed.
func checkDisks(name string, prev []string, disks []protocol.Disk, limit float64, now time.Time) ([]string, []alert.Message) {
	var full []string
	var msgs []alert.Message
	if limit <= 0 {
		return nil, nil
	}
	for _, d := range disks {
		p, was := percent(d.Used, d.Total), slices.Contains(prev, d.Mount)
		switch {
		case p >= limit:
			full = append(full, d.Mount)
			if !was {
				msgs = append(msgs, alert.Message{Title: "Dochází místo na disku: " + name, Body: fmt.Sprintf("Disk %s je zaplněný z %.0f %%, zbývá %s.", d.Mount, p, czBytes(d.Total-min(d.Used, d.Total))), Color: alert.ColorWarn, At: now})
			}
		case was && p > limit-diskRelief:
			full = append(full, d.Mount)
		case was:
			msgs = append(msgs, alert.Message{Title: "Na disku je zase místo: " + name, Body: fmt.Sprintf("Disk %s je zaplněný z %.0f %%.", d.Mount, p), Color: alert.ColorUp, At: now})
		}
	}
	slices.Sort(full)
	return full, msgs
}

// loadFullDisks restores the state, so a restart does not repeat messages.
func (h *Hub) loadFullDisks(id string) ([]string, error) {
	v, err := h.st.Setting(fullDisksKey(id))
	if err != nil || v == "" {
		return nil, err
	}
	var full []string
	if err := json.Unmarshal([]byte(v), &full); err != nil {
		slog.Warn("stav disků nejde přečíst", "chyba", err)
		return nil, nil
	}
	return full, nil
}

func (h *Hub) saveFullDisks(id string, full []string) {
	b, _ := json.Marshal(full)
	if err := h.st.SetSetting(fullDisksKey(id), string(b)); err != nil {
		slog.Error("uložení stavu disků", "chyba", err)
	}
}

func czBytes(n uint64) string {
	v, unit := float64(n)/(1<<20), "MB"
	for _, next := range []string{"GB", "TB"} {
		if v < 1024 {
			break
		}
		v, unit = v/1024, next
	}
	return strings.Replace(fmt.Sprintf("%.1f %s", v, unit), ".", ",", 1)
}
