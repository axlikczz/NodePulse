package server

import (
	"path/filepath"
	"testing"
	"time"

	"nodepulse/internal/alert"
	"nodepulse/internal/protocol"
	"nodepulse/internal/store"
)

func TestDiskAlerts(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.CreateServer(store.Server{ID: "a", Name: "Web", Status: alert.Pending}, "x"); err != nil {
		t.Fatal(err)
	}
	var got []string
	open := func(limit float64) *Hub {
		h, err := NewHub(st, func(m alert.Message) { got = append(got, m.Title+" | "+m.Body) }, time.Minute, limit)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	const gb = 1 << 30
	h := open(90)
	send := func(used uint64) {
		h.seen("a", &protocol.Metrics{Disks: []protocol.Disk{{Mount: "/", Used: used * gb, Total: 100 * gb}, {Mount: "/data", Used: gb, Total: 100 * gb}}})
	}
	for _, used := range []uint64{89, 91, 95, 88, 91} { // 88 is inside the relief band
		send(used)
	}
	if len(got) != 1 || got[0] != "Dochází místo na disku: Web | Disk / je zaplněný z 91 %, zbývá 9,0 GB." {
		t.Fatalf("%q", got)
	}
	h = open(90) // restart
	h.seen("a", nil)
	if f := h.nodes["a"].view().FullDisks; len(f) != 1 || f[0] != "/" {
		t.Fatalf("lost after restart: %v", f)
	}
	send(92)
	if len(got) != 1 {
		t.Fatalf("repeated after restart: %q", got)
	}
	send(80)
	if len(got) != 2 || got[1] != "Na disku je zase místo: Web | Disk / je zaplněný z 80 %." {
		t.Fatalf("%q", got)
	}
	h = open(0) // switched off
	send(99)
	if len(got) != 2 || h.nodes["a"].fullDisks != nil {
		t.Fatalf("%q", got)
	}
}
