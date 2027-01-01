package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"nodepulse/internal/protocol"
)

// each runs a test on SQLite and, when TEST_POSTGRES_URL is set, on PostgreSQL.
func each(t *testing.T, fn func(t *testing.T, s *Store)) {
	t.Run("sqlite", func(t *testing.T) {
		s, err := Open(filepath.Join(t.TempDir(), "složka s mezerou #1.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		fn(t, s)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("TEST_POSTGRES_URL")
		if dsn == "" {
			t.Skip("TEST_POSTGRES_URL is not set")
		}
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
			t.Fatal(err)
		}
		db.Close()
		s, err := Open(dsn)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		fn(t, s)
	})
}

func must(t *testing.T, errs ...error) {
	t.Helper()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestReopenKeepsData(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.db")
	s, err := Open(p)
	must(t, err)
	must(t, s.SetSetting("x", "1"), s.Close())
	s, err = Open(p)
	must(t, err)
	defer s.Close()
	if v, _ := s.Setting("x"); v != "1" {
		t.Fatal(v)
	}
}

func TestUsers(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		now := time.Now()
		if has, err := s.HasUser(); has || err != nil {
			t.Fatal(has, err)
		}
		must(t, s.CreateUser(User{"u", "admin", "h"}), s.CreateSession("a", "u", now.Add(time.Hour)), s.CreateSession("b", "u", now.Add(time.Hour)), s.CreateSession("old", "u", now.Add(-time.Hour)))
		if u, err := s.UserBySession("a", now); err != nil || u.Username != "admin" {
			t.Fatal(u, err)
		}
		if _, err := s.UserBySession("old", now); !errors.Is(err, ErrNotFound) {
			t.Fatal("expired session accepted")
		}
		must(t, s.SetPassword("u", "h2", "a"))
		if _, err := s.UserBySession("b", now); !errors.Is(err, ErrNotFound) {
			t.Fatal("other sessions must end after a password change")
		}
		if u, err := s.UserBySession("a", now); err != nil || u.Hash != "h2" {
			t.Fatal(u, err)
		}
	})
}

func TestServersAndPoints(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		must(t, s.CreateServer(Server{ID: "s", Name: "pí", Status: "pending", CreatedAt: 1}, "tok"))
		v, err := s.ServerByToken("tok")
		if err != nil || v.Host != nil || v.Last != nil {
			t.Fatalf("%+v %v", v, err)
		}
		v.Host, v.Last, v.Status, v.LastSeen = &protocol.Host{Hostname: "pi"}, &protocol.Metrics{CPU: 5}, "up", 9
		must(t, s.SaveServerState(v), s.RenameServer("s", "nový"))
		if v, _ = s.ServerByToken("tok"); v.Host.Hostname != "pi" || v.Last.CPU != 5 || v.Name != "nový" {
			t.Fatalf("%+v", v)
		}
		if err := s.RenameServer("nope", "x"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		temp := 50.0
		must(t, s.AddPoint("s", Point{T: 600, CPU: 10, Temp: &temp}), s.AddPoint("s", Point{T: 660, CPU: 20}), s.AddPoint("s", Point{T: 660, CPU: 30}), s.AddPoint("s", Point{T: 1200, CPU: 90}))
		pts, err := s.Points("s", 0, 2000, 300)
		if err != nil || len(pts) != 2 || pts[0].T != 600 || pts[0].CPU != 20 || *pts[0].Temp != 50 || pts[1].Temp != nil {
			t.Fatalf("%+v %v", pts, err)
		}
		must(t, s.Prune(time.Unix(1000, 0), time.Now()))
		if pts, _ = s.Points("s", 0, 2000, 300); len(pts) != 1 {
			t.Fatal("prune", pts)
		}
	})
}

func TestMonitors(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		m := Monitor{ID: "m", Name: "web", Kind: "http", Target: "https://a", Interval: 60, Timeout: 5, Status: "pending"}
		must(t, s.SaveMonitor(m))
		m.Status, m.Paused, m.CertNotified, m.Info = "up", true, true, []byte(`{"a":1}`)
		must(t, s.SaveMonitor(m))
		got, err := s.Monitor("m")
		if err != nil || got.Status != "up" || !got.Paused || !got.CertNotified || string(got.Info) != `{"a":1}` {
			t.Fatalf("%+v %v", got, err)
		}
		must(t, s.AddCheck("m", 60, true, 100), s.AddCheck("m", 80, true, 200), s.AddCheck("m", 130, true, 100), s.AddCheck("m", 140, false, 0), s.AddCheck("m", 200, false, 0))
		b, err := s.Beats("m", 0, 1000, 60)
		if err != nil || len(b) != 3 || !b[0].OK || *b[0].Latency != 150 || b[1].OK || *b[1].Latency != 100 || b[2].Latency != nil {
			t.Fatalf("%+v %v", b, err)
		}
		if u, err := s.Uptime("m", "2026-01-01"); u != nil || err != nil {
			t.Fatal("no data means unknown, not 0 %", u, err)
		}
		must(t, s.AddDaily("m", "2026-12-31", true), s.AddDaily("m", "2026-12-31", true), s.AddDaily("m", "2027-01-01", false), s.AddDaily("m", "2027-01-01", true))
		if u, _ := s.Uptime("m", "2026-01-01"); *u != 75 {
			t.Fatal(*u)
		}
		must(t, s.OpenIncident(Incident{ID: "i", SubjectKind: "monitor", SubjectID: "m", SubjectName: "web", StartedAt: 100}))
		if l, _ := s.Incidents(500, 10); len(l) != 1 {
			t.Fatal("an open incident is always current")
		}
		i, err := s.CloseIncident("m", 150)
		if err != nil || i.EndedAt != 150 {
			t.Fatal(i, err)
		}
		if i, err = s.CloseIncident("m", 160); i != nil || err != nil {
			t.Fatal("nothing left to close", i, err)
		}
		if l, _ := s.Incidents(151, 10); len(l) != 0 {
			t.Fatal(l)
		}
		must(t, s.SaveStatusPage(StatusPage{ID: "p", Slug: "x", Title: "X", Items: []StatusItem{{"monitor", "m", "Web"}}}), s.DeleteMonitor("m"))
		if p, err := s.StatusPage("x"); err != nil || len(p.Items) != 0 {
			t.Fatal("deleting a monitor must remove it from status pages", p, err)
		}
		if d, _ := s.Daily("m", ""); len(d) != 0 {
			t.Fatal(d)
		}
	})
}

func TestChannelsAndPages(t *testing.T) {
	each(t, func(t *testing.T, s *Store) {
		must(t, s.SaveChannel(Channel{ID: "c", Name: "D", Kind: "discord", Secret: "s", Enabled: true}), s.ChannelResult("c", 5, ""), s.ChannelResult("c", 6, "chyba"))
		if c, err := s.Channel("c"); err != nil || c.LastSent != 5 || c.LastError != "chyba" || !c.Enabled {
			t.Fatalf("%+v %v", c, err)
		}
		must(t, s.DeleteChannel("c"))
		p := StatusPage{ID: "p", Slug: "a", Title: "A", Items: []StatusItem{{"server", "2", "B"}, {"server", "1", "A"}}}
		must(t, s.SaveStatusPage(p))
		p.Slug, p.Items = "b", p.Items[:1]
		must(t, s.SaveStatusPage(p))
		if got, err := s.StatusPage("b"); err != nil || len(got.Items) != 1 || got.Items[0].ID != "2" {
			t.Fatalf("%+v %v", got, err)
		}
		must(t, s.DeleteStatusPage("p"))
		if _, err := s.StatusPage("b"); !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
	})
}
