package server

import (
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"nodepulse/internal/alert"
	"nodepulse/internal/checks"
	"nodepulse/internal/protocol"
	"nodepulse/internal/store"
)

// ---- history ----

type span struct{ length, step int64 }

var spans = map[string]span{
	"1h":  {3600, 60},
	"6h":  {6 * 3600, 60},
	"24h": {24 * 3600, 300},
	"7d":  {7 * 86400, 1800},
	"30d": {30 * 86400, 7200},
}

func (a *App) points(id string, from, to int64, rng string, sp span) ([]store.Point, error) {
	pts, err := a.st.Points(id, from, to+1, sp.step)
	if err != nil || rng != "1h" {
		return pts, err
	}
	live := a.hub.Live(id)
	if len(live) == 0 {
		return pts, nil
	}
	out := []store.Point{}
	for _, p := range pts {
		if p.T < live[0].T/60*60 {
			out = append(out, p)
		}
	}
	for _, p := range live {
		if p.T >= from {
			out = append(out, p)
		}
	}
	return out, nil
}

// timeline returns aligned history for one subject (?id=) or for everything.
func (a *App) timeline(w http.ResponseWriter, r *http.Request) {
	rng := r.URL.Query().Get("range")
	sp, ok := spans[rng]
	if !ok {
		fail(w, 400, "Unknown time range.")
		return
	}
	only := r.URL.Query().Get("id")
	to := time.Now().Unix()
	from := to - sp.length
	servers, err := a.st.Servers()
	if err != nil {
		internal(w, err)
		return
	}
	monitors, err := a.st.Monitors()
	if err != nil {
		internal(w, err)
		return
	}
	pts := map[string][]store.Point{}
	for _, s := range servers {
		if only == "" || only == s.ID {
			if pts[s.ID], err = a.points(s.ID, from, to, rng, sp); err != nil {
				internal(w, err)
				return
			}
		}
	}
	beats := map[string][]store.Beat{}
	for _, m := range monitors {
		if only == "" || only == m.ID {
			if beats[m.ID], err = a.st.Beats(m.ID, from, to+1, sp.step); err != nil {
				internal(w, err)
				return
			}
		}
	}
	inc, err := a.st.Incidents(from, 500)
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, map[string]any{"range": rng, "from": from, "to": to, "step": sp.step, "servers": pts, "monitors": beats, "incidents": inc})
}

func (a *App) incidents(w http.ResponseWriter, r *http.Request) {
	list, err := a.st.Incidents(time.Now().AddDate(0, 0, -90).Unix(), 200)
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, list)
}

// ---- servers ----

func (a *App) listServers(w http.ResponseWriter, r *http.Request) {
	v, err := a.hub.Views()
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, v)
}

func readName(w http.ResponseWriter, name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 80 {
		fail(w, 400, "Enter a name of up to 80 characters.")
		return "", false
	}
	return name, true
}

func (a *App) createServer(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !decode(w, r, &in) {
		return
	}
	name, ok := readName(w, in.Name)
	if !ok {
		return
	}
	tok := randomToken()
	s := store.Server{ID: randomID(), Name: name, CreatedAt: time.Now().Unix(), Status: alert.Pending}
	if err := a.st.CreateServer(s, hashToken(tok)); err != nil {
		internal(w, err)
		return
	}
	a.hub.Add(s)
	a.hub.Broadcast("refresh", nil)
	reply(w, map[string]any{"server": ServerView{Server: s}, "token": tok})
}

func (a *App) renameServer(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if !decode(w, r, &in) {
		return
	}
	name, ok := readName(w, in.Name)
	if !ok {
		return
	}
	if err := a.st.RenameServer(r.PathValue("id"), name); err != nil {
		internal(w, err)
		return
	}
	a.hub.Rename(r.PathValue("id"), name)
	a.hub.Broadcast("refresh", nil)
	reply(w, map[string]any{})
}

func (a *App) deleteServer(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !a.hub.Exists(id) {
		internal(w, store.ErrNotFound)
		return
	}
	a.hub.Remove(id)
	if err := a.st.DeleteServer(id); err != nil {
		internal(w, err)
		return
	}
	a.hub.Broadcast("refresh", nil)
	reply(w, map[string]any{})
}

func (a *App) rotateToken(w http.ResponseWriter, r *http.Request) {
	if a.localID != "" && r.PathValue("id") == a.localID {
		fail(w, 409, "The local agent token is managed by Docker Compose.")
		return
	}
	tok := randomToken()
	if err := a.st.SetServerToken(r.PathValue("id"), hashToken(tok)); err != nil {
		internal(w, err)
		return
	}
	a.hub.Kick(r.PathValue("id"))
	reply(w, map[string]any{"token": tok})
}

func (a *App) listContainers(w http.ResponseWriter, r *http.Request) {
	reply(w, a.hub.Containers(r.PathValue("id")))
}

func (a *App) containerAction(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if !protocol.ValidAction(action) {
		fail(w, 400, "Unknown action.")
		return
	}
	err := a.hub.Command(r.Context(), r.PathValue("id"), r.PathValue("container"), action)
	if errors.Is(err, store.ErrNotFound) {
		internal(w, err)
		return
	}
	if err != nil {
		fail(w, http.StatusBadGateway, "The action failed: "+err.Error()+".")
		return
	}
	reply(w, map[string]any{})
}

// ---- monitors ----

func (a *App) listMonitors(w http.ResponseWriter, r *http.Request) {
	list, err := a.st.Monitors()
	if err != nil {
		internal(w, err)
		return
	}
	out := make([]MonitorView, len(list))
	for i, m := range list {
		out[i] = a.runner.view(m)
	}
	reply(w, out)
}

func validateMonitor(m *store.Monitor) string {
	m.Name, m.Target, m.Expected = strings.TrimSpace(m.Name), strings.TrimSpace(m.Target), strings.TrimSpace(m.Expected)
	if m.Name == "" || len([]rune(m.Name)) > 80 {
		return "Enter a name of up to 80 characters."
	}
	switch m.Kind {
	case checks.KindHTTP:
		u, err := url.Parse(m.Target)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
			return "The address must start with http:// or https://."
		}
		if m.Expected == "" {
			m.Expected = "200-299"
		}
		if _, err := checks.ParseStatus(m.Expected); err != nil {
			return "Enter status codes like 200-299 or 200,401."
		}
	case checks.KindTLS, checks.KindMinecraft:
		if _, _, err := checks.HostPort(m.Target); err != nil {
			return "Enter the address without https://, for example example.com or example.com:25565."
		}
		m.Expected, m.Keyword = "", ""
	default:
		return "Vyberte typ kontroly."
	}
	switch {
	case m.Interval < 20 || m.Interval > 86400:
		return "The interval must be between 20 seconds and 24 hours."
	case m.Timeout < 1 || m.Timeout > 60 || m.Timeout > m.Interval:
		return "The timeout must be 1 to 60 seconds and no longer than the interval."
	case m.Retries < 0 || m.Retries > 10:
		return "The number of retries must be 0 to 10."
	case m.CertDays < 0 || m.CertDays > 365:
		return "Set the certificate warning to 0 to 365 days."
	}
	return ""
}

func (a *App) saveMonitor(w http.ResponseWriter, r *http.Request) {
	var in store.Monitor
	if !decode(w, r, &in) {
		return
	}
	if msg := validateMonitor(&in); msg != "" {
		fail(w, 400, msg)
		return
	}
	a.runnerMu(func() {
		m := store.Monitor{ID: randomID(), CreatedAt: time.Now().Unix(), Status: alert.Pending}
		fresh := true
		if id := r.PathValue("id"); id != "" {
			a.runner.Stop(id)
			old, err := a.st.Monitor(id)
			if err != nil {
				internal(w, err)
				return
			}
			m = old
			fresh = old.Kind != in.Kind || old.Target != in.Target || old.Expected != in.Expected || old.Keyword != in.Keyword
		}
		m.Name, m.Kind, m.Target, m.Interval, m.Timeout, m.Retries = in.Name, in.Kind, in.Target, in.Interval, in.Timeout, in.Retries
		m.Expected, m.Keyword, m.CertDays = in.Expected, in.Keyword, in.CertDays
		if fresh { // what is being checked changed, so the old state no longer applies
			m.Failures, m.Error, m.CertExpires, m.CertNotified, m.Info = 0, "", 0, false, nil
			if !m.Paused {
				m.Status = alert.Pending
			}
			if _, err := a.st.CloseIncident(m.ID, time.Now().Unix()); err != nil {
				internal(w, err)
				return
			}
		}
		if err := a.st.SaveMonitor(m); err != nil {
			internal(w, err)
			return
		}
		if !m.Paused {
			a.runner.start(m, 0)
		}
		a.hub.Broadcast("refresh", nil)
		reply(w, a.runner.view(m))
	})
}

// runnerMu serialises changes of monitors, so one monitor never runs twice.
func (a *App) runnerMu(fn func()) {
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	fn()
}

func (a *App) pauseMonitor(w http.ResponseWriter, r *http.Request) {
	var in struct{ Paused bool }
	if !decode(w, r, &in) {
		return
	}
	a.runnerMu(func() {
		id := r.PathValue("id")
		a.runner.Stop(id)
		m, err := a.st.Monitor(id)
		if err != nil {
			internal(w, err)
			return
		}
		m.Paused, m.Failures, m.Error = in.Paused, 0, ""
		m.Status = alert.Pending
		if in.Paused {
			m.Status = alert.Paused
		}
		if _, err = a.st.CloseIncident(id, time.Now().Unix()); err == nil {
			err = a.st.SaveMonitor(m)
		}
		if err != nil {
			internal(w, err)
			return
		}
		if !m.Paused {
			a.runner.start(m, 0)
		}
		a.hub.Broadcast("refresh", nil)
		reply(w, a.runner.view(m))
	})
}

func (a *App) deleteMonitor(w http.ResponseWriter, r *http.Request) {
	a.runnerMu(func() {
		id := r.PathValue("id")
		if _, err := a.st.Monitor(id); err != nil {
			internal(w, err)
			return
		}
		a.runner.Stop(id)
		if err := a.st.DeleteMonitor(id); err != nil {
			internal(w, err)
			return
		}
		a.hub.Broadcast("refresh", nil)
		reply(w, map[string]any{})
	})
}

func (a *App) checkNow(w http.ResponseWriter, r *http.Request) {
	if !a.runner.Trigger(r.PathValue("id")) {
		fail(w, http.StatusConflict, "The monitor is paused. Resume it first.")
		return
	}
	reply(w, map[string]any{})
}

func (a *App) monitorDays(w http.ResponseWriter, r *http.Request) {
	d, err := a.st.Daily(r.PathValue("id"), daysAgo(90))
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, fillDays(d, 90))
}

// ---- channels ----

func (a *App) listChannels(w http.ResponseWriter, r *http.Request) {
	list, err := a.st.Channels()
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, list)
}

var telegramToken = regexp.MustCompile(`^\d+:[A-Za-z0-9_-]{20,}$`)

func (a *App) saveChannel(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name, Kind, Secret, ChatID string
		Enabled                    bool
	}
	if !decode(w, r, &in) {
		return
	}
	name, ok := readName(w, in.Name)
	if !ok {
		return
	}
	c := store.Channel{ID: randomID(), Kind: in.Kind, CreatedAt: time.Now().Unix()}
	if id := r.PathValue("id"); id != "" {
		old, err := a.st.Channel(id)
		if err != nil {
			internal(w, err)
			return
		}
		c = old
	}
	c.Name, c.Enabled, c.ChatID = name, in.Enabled, strings.TrimSpace(in.ChatID)
	if s := strings.TrimSpace(in.Secret); s != "" { // empty keeps the stored secret
		c.Secret = s
	}
	switch c.Kind {
	case "discord":
		u, err := url.Parse(c.Secret)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			fail(w, 400, "Paste the full Discord webhook URL, it starts with https://.")
			return
		}
		c.ChatID = ""
	case "telegram":
		if !telegramToken.MatchString(c.Secret) {
			fail(w, 400, "A bot token looks like 123456:ABC… and you get it from @BotFather.")
			return
		}
		if c.ChatID == "" {
			fail(w, 400, "Enter the ID of the chat the bot should write to.")
			return
		}
	default:
		fail(w, 400, "Choose Discord or Telegram.")
		return
	}
	if err := a.st.SaveChannel(c); err != nil {
		internal(w, err)
		return
	}
	a.hub.Broadcast("channels", nil)
	reply(w, c)
}

func (a *App) deleteChannel(w http.ResponseWriter, r *http.Request) {
	if err := a.st.DeleteChannel(r.PathValue("id")); err != nil {
		internal(w, err)
		return
	}
	a.hub.Broadcast("channels", nil)
	reply(w, map[string]any{})
}

func (a *App) testChannel(w http.ResponseWriter, r *http.Request) {
	c, err := a.st.Channel(r.PathValue("id"))
	if err != nil {
		internal(w, err)
		return
	}
	if err := a.notifier.Test(r.Context(), c); err != nil {
		fail(w, http.StatusBadGateway, "The message could not be sent: "+err.Error()+".")
		return
	}
	reply(w, map[string]any{})
}

// ---- status pages ----

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func (a *App) listPages(w http.ResponseWriter, r *http.Request) {
	list, err := a.st.StatusPages()
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, list)
}

func (a *App) savePage(w http.ResponseWriter, r *http.Request) {
	var p store.StatusPage
	if !decode(w, r, &p) {
		return
	}
	title, ok := readName(w, p.Title)
	if !ok {
		return
	}
	p.Title, p.Description = title, strings.TrimSpace(p.Description)
	if len(p.Slug) > 60 || !slugPattern.MatchString(p.Slug) {
		fail(w, 400, "Use lowercase letters without accents, digits and hyphens in the address.")
		return
	}
	if len([]rune(p.Description)) > 500 {
		fail(w, 400, "The description can have at most 500 characters.")
		return
	}
	pages, err := a.st.StatusPages()
	if err != nil {
		internal(w, err)
		return
	}
	id := r.PathValue("id")
	found := id == ""
	p.ID, p.CreatedAt = randomID(), time.Now().Unix()
	for _, o := range pages {
		if o.ID == id {
			found, p.ID, p.CreatedAt = true, o.ID, o.CreatedAt
		} else if o.Slug == p.Slug {
			fail(w, http.StatusConflict, "Another status page already uses this address.")
			return
		}
	}
	if !found {
		internal(w, store.ErrNotFound)
		return
	}
	seen := map[string]bool{}
	for i, it := range p.Items {
		exists := it.Kind == "server" && a.hub.Exists(it.ID)
		if it.Kind == "monitor" {
			_, err := a.st.Monitor(it.ID)
			exists = err == nil
		}
		label := strings.TrimSpace(it.Label)
		if !exists || seen[it.ID] || label == "" || len([]rune(label)) > 80 {
			fail(w, 400, "Every item must exist, appear only once and have a name of up to 80 characters.")
			return
		}
		seen[it.ID], p.Items[i].Label = true, label
	}
	if p.Items == nil {
		p.Items = []store.StatusItem{}
	}
	if err := a.st.SaveStatusPage(p); err != nil {
		internal(w, err)
		return
	}
	a.pages.clear()
	reply(w, p)
}

func (a *App) deletePage(w http.ResponseWriter, r *http.Request) {
	if err := a.st.DeleteStatusPage(r.PathValue("id")); err != nil {
		internal(w, err)
		return
	}
	a.pages.clear()
	reply(w, map[string]any{})
}

// The public types list exactly what a visitor may see: no addresses, host
// names or error texts.
type publicDay struct {
	Day    string   `json:"day"`
	Uptime *float64 `json:"uptime"`
}

type publicItem struct {
	Label  string      `json:"label"`
	Kind   string      `json:"kind"`
	Status string      `json:"status"`
	Uptime *float64    `json:"uptime"`
	Days   []publicDay `json:"days"`
}

type publicIncident struct {
	Label     string `json:"label"`
	StartedAt int64  `json:"startedAt"`
	EndedAt   int64  `json:"endedAt"`
}

type publicPage struct {
	Title       string           `json:"title"`
	Description string           `json:"description"`
	UpdatedAt   int64            `json:"updatedAt"`
	Items       []publicItem     `json:"items"`
	Incidents   []publicIncident `json:"incidents"`
}

func fillDays(have []store.Day, n int) []publicDay {
	by := map[string]store.Day{}
	for _, d := range have {
		by[d.Day] = d
	}
	out := make([]publicDay, n)
	for i := range out {
		day := daysAgo(n - i)
		out[i] = publicDay{Day: day}
		if d, ok := by[day]; ok {
			out[i].Uptime = store.Percent([]store.Day{d})
		}
	}
	return out
}

// pageCache shields the database from a busy public page.
type pageCache struct {
	mu sync.Mutex
	m  map[string]publicPage
}

func (c *pageCache) clear() {
	c.mu.Lock()
	c.m = nil
	c.mu.Unlock()
}

func (a *App) publicStatus(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	a.pages.mu.Lock()
	defer a.pages.mu.Unlock()
	now := time.Now()
	if p, ok := a.pages.m[slug]; ok && now.Unix()-p.UpdatedAt < 5 {
		reply(w, p)
		return
	}
	p, err := a.buildPage(slug, now)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusNotFound, "This status page does not exist.")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	if a.pages.m == nil {
		a.pages.m = map[string]publicPage{}
	}
	a.pages.m[slug] = p
	reply(w, p)
}

func (a *App) buildPage(slug string, now time.Time) (publicPage, error) {
	src, err := a.st.StatusPage(slug)
	if err != nil {
		return publicPage{}, err
	}
	p := publicPage{Title: src.Title, Description: src.Description, UpdatedAt: now.Unix(), Items: []publicItem{}, Incidents: []publicIncident{}}
	labels := map[string]string{}
	for _, it := range src.Items {
		item := publicItem{Label: it.Label, Kind: "server"}
		if it.Kind == "server" {
			item.Status = a.hub.Status(it.ID)
		} else {
			m, err := a.st.Monitor(it.ID)
			if err != nil {
				return p, err
			}
			item.Kind, item.Status = m.Kind, m.Status
			if m.Status == alert.Warn { // an expiring certificate is internal information
				item.Status = alert.Up
			}
		}
		days, err := a.st.Daily(it.ID, daysAgo(90))
		if err != nil {
			return p, err
		}
		item.Uptime, item.Days = store.Percent(days), fillDays(days, 90)
		p.Items = append(p.Items, item)
		labels[it.ID] = it.Label
	}
	list, err := a.st.Incidents(now.AddDate(0, 0, -14).Unix(), 500)
	if err != nil {
		return p, err
	}
	for _, i := range list {
		if l, ok := labels[i.SubjectID]; ok && len(p.Incidents) < 30 {
			p.Incidents = append(p.Incidents, publicIncident{l, i.StartedAt, i.EndedAt})
		}
	}
	return p, nil
}

// ---- agent downloads ----

var agentFile = regexp.MustCompile(`^nodepulse-agent-linux-(amd64|arm64|armv7)$`)

func (a *App) download(w http.ResponseWriter, r *http.Request) {
	f := r.PathValue("file")
	if !agentFile.MatchString(f) {
		fail(w, http.StatusNotFound, "There is no such file.")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeFile(w, r, filepath.Join(a.cfg.AgentDir, f))
}

func (a *App) installScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	http.ServeFile(w, r, filepath.Join(a.cfg.AgentDir, "install.sh"))
}
