package server

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"nodepulse/internal/protocol"
	"nodepulse/internal/store"
)

type client struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func (c *client) do(method, path string, in, out any) int {
	c.t.Helper()
	b, _ := json.Marshal(in)
	req, _ := http.NewRequest(method, c.base+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(body, out); err != nil {
			c.t.Fatalf("%s: %v: %s", path, err, body)
		}
	}
	return res.StatusCode
}

func (c *client) ok(method, path string, in, out any) {
	c.t.Helper()
	if code := c.do(method, path, in, out); code != 200 {
		c.t.Fatalf("%s %s: %d", method, path, code)
	}
}

func setup(t *testing.T, offline time.Duration) (*App, *client, *client) {
	t.Helper()
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "index.html"), []byte("app"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "s.html"), []byte("status"), 0o644)
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	app, err := New(Config{WebDir: dir, AgentDir: dir, OfflineAfter: offline, Retention: 24 * time.Hour}, st)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(app.Handler())
	t.Cleanup(func() { srv.Close(); app.Close(context.Background()); st.Close() })
	jar, _ := cookiejar.New(nil)
	return app, &client{t, srv.URL, &http.Client{Jar: jar}}, &client{t, srv.URL, &http.Client{}}
}

func waitFor(t *testing.T, what string, fn func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if fn() {
			return
		}
	}
	t.Fatal("timeout:", what)
}

var admin = map[string]string{"username": "admin", "password": "a long password"}

func TestAuth(t *testing.T) {
	_, c, anon := setup(t, time.Minute)
	for _, p := range []string{"/api/servers", "/api/monitors", "/api/channels", "/api/pages", "/api/incidents", "/api/live", "/api/timeline?range=1h"} {
		if code := anon.do("GET", p, nil, nil); code != 401 {
			t.Errorf("%s without a session: %d", p, code)
		}
	}
	if code := anon.do("POST", "/api/servers/x/containers/y/stop", nil, nil); code != 401 {
		t.Error(code)
	}
	if code := c.do("POST", "/api/setup", map[string]string{"username": "admin", "password": "short"}, nil); code != 400 {
		t.Error("short password", code)
	}
	c.ok("POST", "/api/setup", admin, nil)
	if code := anon.do("POST", "/api/setup", admin, nil); code != 409 {
		t.Error("second setup must be refused", code)
	}
	c.ok("GET", "/api/servers", nil, nil)

	req, _ := http.NewRequest("POST", c.base+"/api/servers", strings.NewReader(`{"name":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example")
	if res, err := c.hc.Do(req); err != nil || res.StatusCode != 403 {
		t.Error("cross-origin write must be refused", res.StatusCode)
	}
	ws, _ := http.NewRequest("GET", c.base+"/api/live", nil)
	ws.Header = http.Header{"Origin": {"https://evil.example"}, "Connection": {"Upgrade"}, "Upgrade": {"websocket"}, "Sec-Websocket-Version": {"13"}, "Sec-Websocket-Key": {"dGhlIHNhbXBsZSBub25jZQ=="}}
	if res, err := c.hc.Do(ws); err != nil || res.StatusCode != 403 {
		t.Error("cross-origin websocket must be refused", res.StatusCode)
	}
	c.ok("POST", "/api/logout", nil, nil)
	if code := c.do("GET", "/api/servers", nil, nil); code != 401 {
		t.Error("signed out", code)
	}
	for range 10 {
		anon.do("POST", "/api/login", map[string]string{"username": "admin", "password": "x"}, nil)
	}
	if code := anon.do("POST", "/api/login", admin, nil); code != 429 {
		t.Error("sign-in attempts must be limited", code)
	}
}

func TestAgentLifecycle(t *testing.T) {
	_, c, anon := setup(t, time.Second)
	c.ok("POST", "/api/setup", admin, nil)
	var created struct {
		Server struct{ ID string }
		Token  string
	}
	c.ok("POST", "/api/servers", map[string]string{"name": "web-01"}, &created)
	id := created.Server.ID
	url := "ws" + strings.TrimPrefix(c.base, "http") + "/api/agent/ws"
	ctx := context.Background()
	dial := func(tok string) (*websocket.Conn, error) {
		ws, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + tok}}})
		return ws, err
	}
	if _, err := dial("spatny"); err == nil {
		t.Fatal("bad token accepted")
	}
	ws, err := dial(created.Token)
	if err != nil {
		t.Fatal(err)
	}
	send := func(m protocol.Message) {
		t.Helper()
		b, _ := json.Marshal(m)
		if err := ws.Write(ctx, websocket.MessageText, b); err != nil {
			t.Fatal(err)
		}
	}
	cid := strings.Repeat("ab", 32)
	send(protocol.Message{Type: "hello", Host: &protocol.Host{Hostname: "h", Docker: true}})
	send(protocol.Message{Type: "metrics", Metrics: &protocol.Metrics{CPU: 42, MemUsed: 1, MemTotal: 4, Disks: []protocol.Disk{{Mount: "/", Used: 1, Total: 2}}}})
	send(protocol.Message{Type: "containers", Containers: []protocol.Container{{ID: cid, Name: "web", State: "running"}}})
	get := func() ServerView {
		var v []ServerView
		c.ok("GET", "/api/servers", nil, &v)
		return v[0]
	}
	waitFor(t, "metrics", func() bool {
		v := get()
		return v.Status == "up" && v.Running == 1 && v.Last != nil && v.Last.CPU == 42
	})

	var tl struct{ Servers map[string][]store.Point }
	c.ok("GET", "/api/timeline?range=1h", nil, &tl)
	if p := tl.Servers[id]; len(p) != 1 || p[0].CPU != 42 || p[0].Mem != 25 || p[0].Disk != 50 {
		t.Fatalf("%+v", p)
	}

	action := "/api/servers/" + id + "/containers/" + cid + "/restart"
	if code := c.do("POST", action, nil, nil); code != 502 {
		t.Fatal("control must be refused when the agent does not allow it", code)
	}
	send(protocol.Message{Type: "hello", Host: &protocol.Host{Hostname: "h", Docker: true, Control: true}})
	waitFor(t, "control", func() bool { return get().Host.Control })
	done := make(chan int, 1)
	go func() { done <- c.do("POST", action, nil, nil) }()
	_, b, err := ws.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var m protocol.Message
	_ = json.Unmarshal(b, &m)
	if m.Command.Action != "restart" || m.Command.Container != cid {
		t.Fatalf("%+v", m.Command)
	}
	send(protocol.Message{Type: "result", Result: &protocol.Result{ID: m.Command.ID}})
	if code := <-done; code != 200 {
		t.Fatal(code)
	}

	c.ok("POST", "/api/pages", map[string]any{"slug": "x", "title": "X", "items": []any{map[string]string{"kind": "server", "id": id, "label": "Web"}}}, nil)
	waitFor(t, "offline", func() bool { return get().Status == "down" })
	var inc []store.Incident
	c.ok("GET", "/api/incidents", nil, &inc)
	if len(inc) != 1 || inc[0].EndedAt != 0 {
		t.Fatalf("%+v", inc)
	}
	send(protocol.Message{Type: "metrics", Metrics: &protocol.Metrics{CPU: 1}})
	waitFor(t, "recovery", func() bool { c.ok("GET", "/api/incidents", nil, &inc); return inc[0].EndedAt > 0 })

	c.ok("POST", "/api/servers/"+id+"/token", nil, nil)
	if _, err := dial(created.Token); err == nil {
		t.Fatal("old token accepted after rotation")
	}
	c.ok("DELETE", "/api/servers/"+id, nil, nil)
	var page publicPage
	anon.ok("GET", "/api/public/status/x", nil, &page)
}

func TestMonitorAlertsAndStatusPage(t *testing.T) {
	app, c, anon := setup(t, time.Minute)
	c.ok("POST", "/api/setup", admin, nil)
	var broken atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken.Load() {
			w.WriteHeader(503)
		}
	}))
	defer target.Close()
	sent := make(chan string, 10)
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { b, _ := io.ReadAll(r.Body); sent <- string(b) }))
	defer hook.Close()

	var raw json.RawMessage
	c.ok("POST", "/api/channels", map[string]any{"name": "D", "kind": "discord", "secret": hook.URL + "/tajne", "enabled": true}, &raw)
	if strings.Contains(string(raw), "tajne") {
		t.Fatal("the API must not return secrets")
	}
	mon := map[string]any{"name": "Web", "kind": "http", "target": target.URL, "interval": 20, "timeout": 5, "retries": 0, "certDays": 14}
	var m MonitorView
	c.ok("POST", "/api/monitors", mon, &m)
	status := func() string {
		x, err := app.st.Monitor(m.ID)
		if err != nil {
			t.Fatal(err)
		}
		return x.Status
	}
	waitFor(t, "up", func() bool { return status() == "up" })
	if len(sent) != 0 {
		t.Fatal("no message for the first success")
	}
	c.ok("POST", "/api/pages", map[string]any{"slug": "verejna", "title": "Stav", "items": []any{map[string]string{"kind": "monitor", "id": m.ID, "label": "Náš web"}}}, nil)

	broken.Store(true)
	c.ok("POST", "/api/monitors/"+m.ID+"/check", nil, nil)
	waitFor(t, "down", func() bool { return status() == "down" })
	if s := <-sent; !strings.Contains(s, "Outage: Web") || !strings.Contains(s, "503") {
		t.Fatal(s)
	}
	c.ok("POST", "/api/monitors/"+m.ID+"/check", nil, nil)
	waitFor(t, "second failure", func() bool { d, _ := app.st.Daily(m.ID, ""); return d[0].Total == 3 })

	anon.ok("GET", "/api/public/status/verejna", nil, &raw)
	for _, leak := range []string{target.URL, "503", m.ID, "127.0.0.1"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("public page leaks %q: %s", leak, raw)
		}
	}
	var page publicPage
	_ = json.Unmarshal(raw, &page)
	if len(page.Items) != 1 || page.Items[0].Status != "down" || len(page.Items[0].Days) != 90 || len(page.Incidents) != 1 {
		t.Fatalf("%+v", page)
	}

	broken.Store(false)
	c.ok("POST", "/api/monitors/"+m.ID+"/check", nil, nil)
	if s := <-sent; !strings.Contains(s, "Recovered: Web") {
		t.Fatal(s)
	}
	if len(sent) != 0 {
		t.Fatal("a continuing outage must not notify again")
	}
	c.ok("POST", "/api/monitors/"+m.ID+"/pause", map[string]bool{"paused": true}, &m)
	if code := c.do("POST", "/api/monitors/"+m.ID+"/check", nil, nil); m.Status != "paused" || code != 409 {
		t.Fatal(m.Status, code)
	}
	c.ok("DELETE", "/api/monitors/"+m.ID, nil, nil)
}

func TestValidation(t *testing.T) {
	_, c, anon := setup(t, time.Minute)
	c.ok("POST", "/api/setup", admin, nil)
	base := func(k string, v any) map[string]any {
		m := map[string]any{"name": "a", "kind": "http", "target": "https://a.cz", "interval": 60, "timeout": 5, "retries": 1, "certDays": 14}
		m[k] = v
		return m
	}
	for _, in := range []map[string]any{base("name", " "), base("target", "a.cz"), base("target", "file:///etc/passwd"), base("kind", "x"), base("interval", 1), base("timeout", 61), base("expected", "abc"), base("retries", -1)} {
		if code := c.do("POST", "/api/monitors", in, nil); code != 400 {
			t.Errorf("%v: %d", in, code)
		}
	}
	if code := c.do("POST", "/api/pages", map[string]any{"slug": "Špatná adresa", "title": "a"}, nil); code != 400 {
		t.Error(code)
	}
	for p, want := range map[string]int{"/": 200, "/s/cokoli": 200, "/nic": 404, "/../../etc/passwd": 404, "/api/nic": 404, "/download/../install.sh": 404, "/download/passwd": 404, "/api/public/status/nic": 404, "/healthz": 200} {
		if code := anon.do("GET", p, nil, nil); code != want {
			t.Errorf("%s: %d, want %d", p, code, want)
		}
	}
}

func TestBucketsAndFlush(t *testing.T) {
	n := &node{}
	var flushed []store.Point
	for ts := int64(6000); ts < 6000+2*3600; ts += 3 {
		if f := n.record(store.Point{T: ts, CPU: 50}); f != nil {
			flushed = append(flushed, *f)
		}
	}
	if len(flushed) != 119 || flushed[0].T != 6000 || flushed[0].CPU != 50 {
		t.Fatal(len(flushed))
	}
	if len(n.live) > 370 || len(n.live) < 355 {
		t.Fatal("memory history must stay bounded", len(n.live))
	}
}

func TestLocalAgentRecovery(t *testing.T) {
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	cfg := Config{LocalTokenFile: filepath.Join(dir, "token"), OfflineAfter: time.Minute}
	var id, previous string
	for _, mode := range []string{"initial", "restart", "lost", "mismatch"} {
		if mode == "lost" {
			if err := os.Remove(cfg.LocalTokenFile); err != nil {
				t.Fatal(err)
			}
		}
		if mode == "mismatch" {
			if err := os.WriteFile(cfg.LocalTokenFile, []byte("stale"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		a, err := New(cfg, st)
		if err != nil {
			t.Fatal(err)
		}
		defer a.stop()
		b, err := os.ReadFile(cfg.LocalTokenFile)
		if err != nil {
			t.Fatal(err)
		}
		srv, err := st.ServerByToken(hashToken(string(b)))
		if err != nil || srv.ID == "" || (id != "" && srv.ID != id) {
			t.Fatalf("%s: wrong agent: %v", mode, err)
		}
		if mode == "restart" && previous != string(b) {
			t.Fatal("unnecessary rotation")
		}
		id, previous = srv.ID, string(b)
		req := httptest.NewRequest("POST", "/", nil)
		req.SetPathValue("id", id)
		w := httptest.NewRecorder()
		a.rotateToken(w, req)
		if w.Code != 409 {
			t.Fatalf("rotation: %d", w.Code)
		}
	}
}
