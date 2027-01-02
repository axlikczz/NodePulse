package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"nodepulse/internal/alert"
	"nodepulse/internal/protocol"
	"nodepulse/internal/store"
)

const (
	liveStep   = 10 // seconds per point in the in-memory history
	liveWindow = 3600
)

// node is the live state of one monitored server.
type node struct {
	local      bool
	srv        store.Server
	fullDisks  []string
	containers []protocol.Container
	conn       *agentConn
	live       []store.Point
	cur        bucket
	minute     bucket
}

type agentConn struct {
	ws      *websocket.Conn
	pending map[string]chan string
}

// bucket averages samples that fall into the same time slot.
type bucket struct {
	t, n  int64
	sum   store.Point
	temp  float64
	tempN int64
}

func (b *bucket) add(p store.Point) {
	b.n++
	b.sum.CPU += p.CPU
	b.sum.Mem += p.Mem
	b.sum.Disk += p.Disk
	b.sum.Rx += p.Rx
	b.sum.Tx += p.Tx
	b.sum.Load += p.Load
	if p.Temp != nil {
		b.temp += *p.Temp
		b.tempN++
	}
}

func (b *bucket) avg() store.Point {
	n := float64(max(1, b.n))
	p := store.Point{T: b.t, CPU: b.sum.CPU / n, Mem: b.sum.Mem / n, Disk: b.sum.Disk / n, Rx: b.sum.Rx / n, Tx: b.sum.Tx / n, Load: b.sum.Load / n}
	if b.tempN > 0 {
		t := b.temp / float64(b.tempN)
		p.Temp = &t
	}
	return p
}

func percent(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return math.Min(100, float64(used)/float64(total)*100)
}

func toPoint(m protocol.Metrics, now int64) store.Point {
	p := store.Point{T: now, CPU: m.CPU, Mem: percent(m.MemUsed, m.MemTotal), Rx: m.Rx, Tx: m.Tx, Load: m.Load1, Temp: m.Temp}
	for _, d := range m.Disks { // the fullest disk is the one that matters
		p.Disk = max(p.Disk, percent(d.Used, d.Total))
	}
	return p
}

// Hub owns live server state, agent connections and dashboard subscribers.
type Hub struct {
	st           *store.Store
	notify       func(alert.Message)
	offlineAfter time.Duration
	diskLimit    float64

	mu    sync.Mutex
	nodes map[string]*node

	subMu sync.Mutex
	subs  map[chan []byte]struct{}
}

func NewHub(st *store.Store, notify func(alert.Message), offlineAfter time.Duration, diskLimit float64) (*Hub, error) {
	h := &Hub{st: st, notify: notify, offlineAfter: offlineAfter, diskLimit: diskLimit, nodes: map[string]*node{}, subs: map[chan []byte]struct{}{}}
	list, err := st.Servers()
	if err != nil {
		return nil, err
	}
	for _, s := range list {
		if s.Status == alert.Up { // give agents time to reconnect after a restart
			s.LastSeen = time.Now().Unix()
		}
		n := &node{srv: s}
		if diskLimit > 0 {
			if n.fullDisks, err = h.loadFullDisks(s.ID); err != nil {
				return nil, err
			}
		}
		h.nodes[s.ID] = n
	}
	return h, nil
}

// ---- dashboard subscribers ----

func (h *Hub) Broadcast(kind string, data any) {
	b, err := json.Marshal(map[string]any{"type": kind, "data": data})
	if err != nil {
		return
	}
	h.subMu.Lock()
	defer h.subMu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- b:
		default: // too slow: disconnect, the client reloads after reconnecting
			delete(h.subs, ch)
			close(ch)
		}
	}
}

func (h *Hub) subscribe() chan []byte {
	ch := make(chan []byte, 256)
	h.subMu.Lock()
	h.subs[ch] = struct{}{}
	h.subMu.Unlock()
	return ch
}

func (h *Hub) unsubscribe(ch chan []byte) {
	h.subMu.Lock()
	defer h.subMu.Unlock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
}

// ---- state ----

type ServerView struct {
	Local bool `json:"local,omitempty"`
	store.Server
	FullDisks  []string `json:"fullDisks,omitempty"`
	Uptime     *float64 `json:"uptime"`
	Containers int      `json:"containers"`
	Running    int      `json:"running"`
}

func (n *node) view() ServerView {
	v := ServerView{Local: n.local, Server: n.srv, FullDisks: n.fullDisks, Containers: len(n.containers)}
	for _, c := range n.containers {
		if c.State == "running" {
			v.Running++
		}
	}
	return v
}

func (h *Hub) Views() ([]ServerView, error) {
	list, err := h.st.Servers() // keeps the order
	if err != nil {
		return nil, err
	}
	out := make([]ServerView, 0, len(list))
	h.mu.Lock()
	for _, s := range list {
		if n := h.nodes[s.ID]; n != nil {
			out = append(out, n.view())
		}
	}
	h.mu.Unlock()
	for i := range out {
		if out[i].Uptime, err = h.st.Uptime(out[i].ID, daysAgo(30)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (h *Hub) Add(s store.Server) {
	h.mu.Lock()
	h.nodes[s.ID] = &node{srv: s}
	h.mu.Unlock()
}

func (h *Hub) Rename(id, name string) {
	h.mu.Lock()
	if n := h.nodes[id]; n != nil {
		n.srv.Name = name
	}
	h.mu.Unlock()
}

// Kick closes the agent connection, for example after its token changed.
func (h *Hub) Kick(id string) {
	h.mu.Lock()
	var c *agentConn
	if n := h.nodes[id]; n != nil {
		c, n.conn = n.conn, nil
	}
	h.mu.Unlock()
	if c != nil {
		_ = c.ws.CloseNow()
	}
}

func (h *Hub) Remove(id string) {
	h.Kick(id)
	h.mu.Lock()
	delete(h.nodes, id)
	h.mu.Unlock()
}

func (h *Hub) Exists(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.nodes[id] != nil
}

func (h *Hub) Status(id string) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := h.nodes[id]; n != nil {
		return n.srv.Status
	}
	return alert.Pending
}

func (h *Hub) Containers(id string) []protocol.Container {
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := h.nodes[id]; n != nil && n.containers != nil {
		return n.containers
	}
	return []protocol.Container{}
}

// Live returns the recent high-resolution points from memory.
func (h *Hub) Live(id string) []store.Point {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := h.nodes[id]
	if n == nil {
		return nil
	}
	out := append([]store.Point{}, n.live...)
	if n.cur.n > 0 {
		out = append(out, n.cur.avg())
	}
	return out
}

func (h *Hub) onHello(id string, host protocol.Host) {
	h.mu.Lock()
	n := h.nodes[id]
	if n == nil {
		h.mu.Unlock()
		return
	}
	n.srv.Host = &host
	if !host.Docker {
		n.containers = nil
	}
	h.mu.Unlock()
	h.seen(id, nil)
}

func (h *Hub) onContainers(id string, list []protocol.Container) {
	if list == nil {
		list = []protocol.Container{}
	}
	h.mu.Lock()
	if n := h.nodes[id]; n != nil {
		n.containers = list
	}
	h.mu.Unlock()
	h.Broadcast("containers", map[string]any{"serverId": id, "containers": list})
}

// seen records a sign of life and, when given, a metrics sample.
func (h *Hub) seen(id string, m *protocol.Metrics) {
	now := time.Now()
	h.mu.Lock()
	n := h.nodes[id]
	if n == nil {
		h.mu.Unlock()
		return
	}
	prev := n.srv.Status
	n.srv.Status, n.srv.LastSeen = alert.Up, now.Unix()
	var flush *store.Point
	var msgs []alert.Message
	if m != nil {
		m.TS = now.Unix() // the server clock is authoritative
		n.srv.Last = m
		p := toPoint(*m, now.Unix())
		flush = n.record(p)
		n.fullDisks, msgs = checkDisks(n.srv.Name, n.fullDisks, m.Disks, h.diskLimit, now)
	}
	srv, view := n.srv, n.view()
	h.mu.Unlock()

	if flush != nil {
		if err := h.st.AddPoint(id, *flush); err != nil {
			slog.Error("saving metrics", "error", err)
		}
	}
	if flush != nil || prev != alert.Up || m == nil {
		if err := h.st.SaveServerState(srv); err != nil {
			slog.Error("saving the server state", "error", err)
		}
	}
	if prev == alert.Down {
		closeIncident(h.st, srv.ID, srv.Name, "Server", now, h.notify)
		h.Broadcast("incidents", nil)
	}
	if len(msgs) > 0 {
		h.saveFullDisks(id, view.FullDisks)
		for _, msg := range msgs {
			h.notify(msg)
		}
	}
	h.Broadcast("server", view)
}

// record adds a point to memory and returns a finished minute to persist.
func (n *node) record(p store.Point) (flush *store.Point) {
	if t := p.T / liveStep * liveStep; t != n.cur.t {
		if n.cur.n > 0 {
			n.live = append(n.live, n.cur.avg())
		}
		n.cur = bucket{t: t}
		cut := 0
		for cut < len(n.live) && n.live[cut].T < p.T-liveWindow-60 {
			cut++
		}
		n.live = n.live[cut:]
	}
	n.cur.add(p)
	if t := p.T / 60 * 60; t != n.minute.t {
		if n.minute.n > 0 {
			avg := n.minute.avg()
			flush = &avg
		}
		n.minute = bucket{t: t}
	}
	n.minute.add(p)
	return flush
}

// Flush persists unfinished minutes before shutdown.
func (h *Hub) Flush() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for id, n := range h.nodes {
		if n.minute.n > 0 {
			_ = h.st.AddPoint(id, n.minute.avg())
			n.minute = bucket{}
		}
		if n.srv.LastSeen > 0 {
			_ = h.st.SaveServerState(n.srv)
		}
	}
}

// Watch marks silent servers as down and counts their daily availability.
func (h *Hub) Watch(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	lastMinute := time.Now().Unix() / 60
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			h.checkOffline(now)
			if m := now.Unix() / 60; m != lastMinute {
				lastMinute = m
				h.countDaily(now)
			}
		}
	}
}

func (h *Hub) checkOffline(now time.Time) {
	type change struct {
		srv  store.Server
		view ServerView
	}
	var changed []change
	h.mu.Lock()
	for _, n := range h.nodes {
		if n.srv.Status == alert.Up && now.Sub(time.Unix(n.srv.LastSeen, 0)) > h.offlineAfter {
			n.srv.Status = alert.Down
			changed = append(changed, change{n.srv, n.view()})
		}
	}
	h.mu.Unlock()
	for _, c := range changed {
		if err := h.st.SaveServerState(c.srv); err != nil {
			slog.Error("saving the server state", "error", err)
		}
		openIncident(h.st, "server", c.srv.ID, c.srv.Name, "Server", "the agent stopped reporting", now, h.notify)
		h.Broadcast("incidents", nil)
		h.Broadcast("server", c.view)
	}
}

func (h *Hub) countDaily(now time.Time) {
	h.mu.Lock()
	status := map[string]string{}
	for id, n := range h.nodes {
		status[id] = n.srv.Status
	}
	h.mu.Unlock()
	for id, s := range status {
		if s == alert.Up || s == alert.Down {
			if err := h.st.AddDaily(id, now.Format(time.DateOnly), s == alert.Up); err != nil {
				slog.Error("saving availability", "error", err)
			}
		}
	}
}

// ---- agents ----

func (a *App) agentWS(w http.ResponseWriter, r *http.Request) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || tok == "" {
		fail(w, http.StatusUnauthorized, "missing token")
		return
	}
	srv, err := a.st.ServerByToken(hashToken(tok))
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusUnauthorized, "invalid token")
		return
	}
	if err != nil {
		internal(w, err)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true}) // authenticated by token, not by cookie
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(4 << 20)
	h := a.hub
	c := &agentConn{ws: ws, pending: map[string]chan string{}}
	h.mu.Lock()
	n := h.nodes[srv.ID]
	if n == nil {
		h.mu.Unlock()
		return
	}
	old := n.conn
	n.conn = c
	h.mu.Unlock()
	if old != nil {
		_ = old.ws.CloseNow()
	}
	slog.Info("agent connected", "server", srv.Name)
	defer func() {
		h.mu.Lock()
		if n.conn == c {
			n.conn = nil
		}
		for id, ch := range c.pending {
			ch <- "the connection to the agent was lost"
			delete(c.pending, id)
		}
		h.mu.Unlock()
		slog.Info("agent disconnected", "server", srv.Name)
	}()
	for {
		ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
		_, b, err := ws.Read(ctx)
		cancel()
		if err != nil {
			return
		}
		var m protocol.Message
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch {
		case m.Type == protocol.TypeHello && m.Host != nil:
			h.onHello(srv.ID, *m.Host)
		case m.Type == protocol.TypeMetrics && m.Metrics != nil:
			h.seen(srv.ID, m.Metrics)
		case m.Type == protocol.TypeContainers:
			h.onContainers(srv.ID, m.Containers)
		case m.Type == protocol.TypeResult && m.Result != nil:
			h.mu.Lock()
			if ch := c.pending[m.Result.ID]; ch != nil {
				ch <- m.Result.Error
				delete(c.pending, m.Result.ID)
			}
			h.mu.Unlock()
		}
	}
}

// Command sends a container action to the agent and waits for the result.
func (h *Hub) Command(ctx context.Context, serverID, container, action string) error {
	h.mu.Lock()
	n := h.nodes[serverID]
	switch {
	case n == nil:
		h.mu.Unlock()
		return store.ErrNotFound
	case n.conn == nil:
		h.mu.Unlock()
		return errors.New("the server is not connected")
	case n.srv.Host == nil || !n.srv.Host.Control:
		h.mu.Unlock()
		return errors.New("container control is not enabled on this server")
	}
	c, id, ch := n.conn, randomID(), make(chan string, 1)
	c.pending[id] = ch
	h.mu.Unlock()

	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	b, _ := json.Marshal(protocol.Message{Type: protocol.TypeCommand, Command: &protocol.Command{ID: id, Action: action, Container: container}})
	err := c.ws.Write(ctx, websocket.MessageText, b)
	if err == nil {
		select {
		case text := <-ch:
			if text != "" {
				return errors.New(text)
			}
			return nil
		case <-ctx.Done():
			err = errors.New("the agent did not answer in time")
		}
	}
	h.mu.Lock()
	delete(c.pending, id)
	h.mu.Unlock()
	return err
}
