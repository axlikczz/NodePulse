// Package server is the HTTP API, the live hub and the monitor scheduler.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"nodepulse/internal/alert"
	"nodepulse/internal/checks"
	"nodepulse/internal/store"
)

type Config struct {
	WebDir         string
	AgentDir       string
	LocalTokenFile string
	TelegramAPI    string
	Version        string
	OfflineAfter   time.Duration
	DiskLimit      float64 // percent, 0 turns disk alerts off
	Retention      time.Duration
}

type App struct {
	cfg      Config
	st       *store.Store
	hub      *Hub
	runner   *Runner
	notifier *alert.Notifier
	limit    limiter
	localID  string
	setupMu  sync.Mutex
	pages    pageCache
	stop     context.CancelFunc
	ctx      context.Context
}

func New(cfg Config, st *store.Store) (*App, error) {
	a := &App{cfg: cfg, st: st, limit: limiter{hits: map[string][]time.Time{}}}
	a.ctx, a.stop = context.WithCancel(context.Background())
	a.notifier = alert.NewNotifier(st, cfg.TelegramAPI)
	var err error
	if a.hub, err = NewHub(st, a.notifier.Notify, cfg.OfflineAfter, cfg.DiskLimit); err != nil {
		return nil, err
	}
	a.notifier.OnResult = func() { a.hub.Broadcast("channels", nil) }
	a.runner = &Runner{st: st, checker: &checks.Checker{}, notify: a.notifier.Notify, broadcast: a.hub.Broadcast, jobs: map[string]*job{}}
	if err := a.localServer(); err != nil {
		return nil, err
	}
	return a, nil
}

// localServer registers the machine NodePulse runs on, once, and hands the
// token to the agent in the same Compose project through a shared file.
func (a *App) localServer() error {
	if a.cfg.LocalTokenFile == "" {
		return nil
	}
	id, err := a.st.Setting("local_server")
	if err != nil {
		return err
	}
	if id != "" {
		if !a.hub.Exists(id) {
			return nil
		} // deliberately removed
		a.localID = id
		a.hub.nodes[id].local = true
		// Restored databases may have no matching token volume.
		data, err := os.ReadFile(a.cfg.LocalTokenFile)
		if err == nil {
			srv, e := a.st.ServerByToken(hashToken(strings.TrimSpace(string(data))))
			if e == nil && srv.ID == id {
				return nil
			}
			if e != nil && !errors.Is(e, store.ErrNotFound) {
				return e
			}
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	tok := randomToken()
	if err := os.MkdirAll(filepath.Dir(a.cfg.LocalTokenFile), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(a.cfg.LocalTokenFile, []byte(tok), 0o600); err != nil {
		return err
	}
	if id != "" {
		return a.st.SetServerToken(id, hashToken(tok))
	}
	s := store.Server{ID: randomID(), Name: "This server", CreatedAt: time.Now().Unix(), Status: alert.Pending}
	if err := a.st.CreateServer(s, hashToken(tok)); err != nil {
		return err
	}
	a.hub.Add(s)
	a.localID = s.ID
	a.hub.nodes[s.ID].local = true
	return a.st.SetSetting("local_server", s.ID)
}

// Start launches the background work.
func (a *App) Start() error {
	go a.hub.Watch(a.ctx)
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if err := a.st.Prune(time.Now().Add(-a.cfg.Retention), time.Now()); err != nil {
				slog.Error("deleting old data", "error", err)
			}
			select {
			case <-a.ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return a.runner.StartAll()
}

func (a *App) Close(ctx context.Context) {
	a.stop()
	a.runner.StopAll()
	a.hub.Flush()
	a.notifier.Wait(ctx)
}

// ---- helpers ----

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func internal(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "The item no longer exists.")
		return
	}
	slog.Error("request failed", "error", err)
	fail(w, http.StatusInternalServerError, "A server error occurred. See the log for details.")
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	// requiring JSON makes browsers send a CORS preflight for foreign sites
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, http.StatusUnsupportedMediaType, "Expected JSON.")
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "The request cannot be read.")
		return false
	}
	return true
}

// ---- routes ----

func (a *App) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := a.st.Ping(r.Context()); err != nil {
			fail(w, http.StatusServiceUnavailable, "the database is not responding")
			return
		}
		reply(w, map[string]string{"status": "ok"})
	})
	m.HandleFunc("GET /api/session", a.session)
	m.HandleFunc("POST /api/setup", a.setup)
	m.HandleFunc("POST /api/login", a.login)
	m.HandleFunc("POST /api/logout", a.logout)
	m.HandleFunc("GET /api/public/status/{slug}", a.publicStatus)
	m.HandleFunc("GET /api/agent/ws", a.agentWS)
	m.HandleFunc("GET /install.sh", a.installScript)
	m.HandleFunc("GET /download/{file}", a.download)

	for route, h := range map[string]http.HandlerFunc{
		"POST /api/password":               a.password,
		"GET /api/live":                    a.live,
		"GET /api/timeline":                a.timeline,
		"GET /api/incidents":               a.incidents,
		"GET /api/servers":                 a.listServers,
		"POST /api/servers":                a.createServer,
		"PATCH /api/servers/{id}":          a.renameServer,
		"DELETE /api/servers/{id}":         a.deleteServer,
		"POST /api/servers/{id}/token":     a.rotateToken,
		"GET /api/servers/{id}/containers": a.listContainers,
		"POST /api/servers/{id}/containers/{container}/{action}": a.containerAction,
		"GET /api/monitors":             a.listMonitors,
		"POST /api/monitors":            a.saveMonitor,
		"PUT /api/monitors/{id}":        a.saveMonitor,
		"DELETE /api/monitors/{id}":     a.deleteMonitor,
		"POST /api/monitors/{id}/check": a.checkNow,
		"POST /api/monitors/{id}/pause": a.pauseMonitor,
		"GET /api/monitors/{id}/days":   a.monitorDays,
		"GET /api/channels":             a.listChannels,
		"POST /api/channels":            a.saveChannel,
		"PUT /api/channels/{id}":        a.saveChannel,
		"DELETE /api/channels/{id}":     a.deleteChannel,
		"POST /api/channels/{id}/test":  a.testChannel,
		"GET /api/pages":                a.listPages,
		"POST /api/pages":               a.savePage,
		"PUT /api/pages/{id}":           a.savePage,
		"DELETE /api/pages/{id}":        a.deletePage,
	} {
		m.HandleFunc(route, a.auth(h))
	}
	m.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) { fail(w, http.StatusNotFound, "Unknown API address.") })
	m.HandleFunc("/", a.static)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		m.ServeHTTP(w, r)
	})
}

// static serves the exported Next.js site.
func (a *App) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		fail(w, http.StatusMethodNotAllowed, "This method is not allowed here.")
		return
	}
	p := path.Clean("/" + r.URL.Path)
	if strings.HasPrefix(p, "/s/") {
		p = "/s" // one exported page renders every public status page
	}
	if p == "/" {
		p = "/index"
	}
	for _, c := range []string{p, p + ".html"} {
		f := filepath.Join(a.cfg.WebDir, filepath.FromSlash(c))
		if st, err := os.Stat(f); err == nil && st.Mode().IsRegular() {
			if strings.HasPrefix(p, "/_next/static/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			http.ServeFile(w, r, f)
			return
		}
	}
	b, err := os.ReadFile(filepath.Join(a.cfg.WebDir, "404.html"))
	if err != nil {
		b = []byte("Page not found.")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(b)
}

func (a *App) live(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // origin is checked in auth
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ctx := ws.CloseRead(r.Context())
	ch := a.hub.subscribe()
	defer a.hub.unsubscribe(ch)
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		var err error
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		select {
		case <-ctx.Done():
			cancel()
			return
		case <-a.ctx.Done():
			cancel()
			_ = ws.Close(websocket.StatusGoingAway, "server is shutting down")
			return
		case b, ok := <-ch:
			if !ok {
				cancel()
				return
			}
			err = ws.Write(wctx, websocket.MessageText, b)
		case <-ping.C:
			if _, _, uerr := a.user(r); uerr != nil { // signed out elsewhere
				cancel()
				_ = ws.Close(websocket.StatusPolicyViolation, "signed out")
				return
			}
			err = ws.Ping(wctx)
		}
		cancel()
		if err != nil {
			return
		}
	}
}
