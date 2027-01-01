package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"nodepulse/internal/protocol"
)

// ---- users and sessions ----

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Hash     string `json:"-"`
}

func (s *Store) HasUser() (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n > 0, err
}

func (s *Store) CreateUser(u User) error {
	return s.exec(`INSERT INTO users (id, username, password_hash, created_at) VALUES (?, ?, ?, ?)`, u.ID, u.Username, u.Hash, time.Now().Unix())
}

func scanUser(r scanner) (u User, err error) {
	err = r.Scan(&u.ID, &u.Username, &u.Hash)
	return
}

func (s *Store) UserByName(name string) (User, error) {
	return scanUser(s.db.QueryRow(s.q(`SELECT id, username, password_hash FROM users WHERE username = ?`), name))
}

func (s *Store) UserBySession(hash string, now time.Time) (User, error) {
	return scanUser(s.db.QueryRow(s.q(`SELECT u.id, u.username, u.password_hash FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.token_hash = ? AND s.expires_at > ?`), hash, now.Unix()))
}

func (s *Store) CreateSession(hash, userID string, expires time.Time) error {
	return s.exec(`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)`, hash, userID, expires.Unix())
}

func (s *Store) DeleteSession(hash string) error {
	return s.exec(`DELETE FROM sessions WHERE token_hash = ?`, hash)
}

// SetPassword also signs out every other session of the user.
func (s *Store) SetPassword(userID, hash, keepSession string) error {
	return s.tx(func(exec func(string, ...any) error) error {
		if err := exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, userID); err != nil {
			return err
		}
		return exec(`DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, keepSession)
	})
}

// ---- servers ----

type Server struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	CreatedAt int64             `json:"createdAt"`
	LastSeen  int64             `json:"lastSeen"`
	Status    string            `json:"status"`
	Host      *protocol.Host    `json:"host"`
	Last      *protocol.Metrics `json:"last"`
}

const serverCols = `id, name, created_at, last_seen, status, host, last`

func scanServer(r scanner) (v Server, err error) {
	var host, last string
	if err = r.Scan(&v.ID, &v.Name, &v.CreatedAt, &v.LastSeen, &v.Status, &host, &last); err != nil {
		return
	}
	_ = json.Unmarshal([]byte(host), &v.Host)
	_ = json.Unmarshal([]byte(last), &v.Last)
	return
}

func (s *Store) Servers() ([]Server, error) {
	return collect(s, scanServer, `SELECT `+serverCols+` FROM servers ORDER BY created_at, name`)
}

func (s *Store) ServerByToken(hash string) (Server, error) {
	return scanServer(s.db.QueryRow(s.q(`SELECT `+serverCols+` FROM servers WHERE token_hash = ?`), hash))
}

func (s *Store) CreateServer(v Server, tokenHash string) error {
	return s.exec(`INSERT INTO servers (id, name, token_hash, created_at, last_seen, status, host, last) VALUES (?, ?, ?, ?, 0, ?, 'null', 'null')`, v.ID, v.Name, tokenHash, v.CreatedAt, v.Status)
}

func (s *Store) RenameServer(id, name string) error {
	return s.execOne(`UPDATE servers SET name = ? WHERE id = ?`, name, id)
}

func (s *Store) SetServerToken(id, hash string) error {
	return s.execOne(`UPDATE servers SET token_hash = ? WHERE id = ?`, hash, id)
}

func (s *Store) SaveServerState(v Server) error {
	host, _ := json.Marshal(v.Host)
	last, _ := json.Marshal(v.Last)
	return s.exec(`UPDATE servers SET last_seen = ?, status = ?, host = ?, last = ? WHERE id = ?`, v.LastSeen, v.Status, string(host), string(last), v.ID)
}

func (s *Store) deleteSubject(id string, own ...string) error {
	return s.tx(func(exec func(string, ...any) error) error {
		for _, q := range append(own, `DELETE FROM daily WHERE subject_id = ?`, `DELETE FROM incidents WHERE subject_id = ?`, `DELETE FROM status_items WHERE subject_id = ?`) {
			if err := exec(q, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DeleteServer(id string) error {
	return s.deleteSubject(id, `DELETE FROM servers WHERE id = ?`, `DELETE FROM metrics WHERE server_id = ?`, `DELETE FROM settings WHERE name = 'full_disks:' || ?`)
}

// Point is one (averaged) sample of a server; Mem and Disk are percentages.
type Point struct {
	T    int64    `json:"t"`
	CPU  float64  `json:"cpu"`
	Mem  float64  `json:"mem"`
	Disk float64  `json:"disk"`
	Rx   float64  `json:"rx"`
	Tx   float64  `json:"tx"`
	Load float64  `json:"load"`
	Temp *float64 `json:"temp"`
}

func (s *Store) AddPoint(serverID string, p Point) error {
	return s.exec(`INSERT INTO metrics (server_id, ts, cpu, mem, disk, rx, tx, load1, temp) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (server_id, ts) DO UPDATE SET cpu = excluded.cpu, mem = excluded.mem, disk = excluded.disk, rx = excluded.rx, tx = excluded.tx, load1 = excluded.load1, temp = excluded.temp`,
		serverID, p.T, p.CPU, p.Mem, p.Disk, p.Rx, p.Tx, p.Load, p.Temp)
}

// Points averages samples into buckets of step seconds.
func (s *Store) Points(serverID string, from, to, step int64) ([]Point, error) {
	return collect(s, func(r scanner) (p Point, err error) {
		err = r.Scan(&p.T, &p.CPU, &p.Mem, &p.Disk, &p.Rx, &p.Tx, &p.Load, &p.Temp)
		return
	}, `SELECT b, AVG(cpu), AVG(mem), AVG(disk), AVG(rx), AVG(tx), AVG(load1), AVG(temp) FROM (
		SELECT (ts / CAST(? AS BIGINT)) * CAST(? AS BIGINT) AS b, cpu, mem, disk, rx, tx, load1, temp FROM metrics WHERE server_id = ? AND ts >= ? AND ts < ?
	) x GROUP BY b ORDER BY b`, step, step, serverID, from, to)
}

// ---- monitors ----

type Monitor struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Kind         string          `json:"kind"`
	Target       string          `json:"target"`
	Interval     int64           `json:"interval"`
	Timeout      int64           `json:"timeout"`
	Retries      int64           `json:"retries"`
	Expected     string          `json:"expected"`
	Keyword      string          `json:"keyword"`
	CertDays     int64           `json:"certDays"`
	Paused       bool            `json:"paused"`
	CreatedAt    int64           `json:"createdAt"`
	Status       string          `json:"status"`
	Failures     int64           `json:"-"`
	CertNotified bool            `json:"-"`
	LastCheck    int64           `json:"lastCheck"`
	Latency      int64           `json:"latency"`
	Error        string          `json:"error"`
	CertExpires  int64           `json:"certExpires"`
	Info         json.RawMessage `json:"info"`
}

const monitorCols = `id, name, kind, target, interval_s, timeout_s, retries, expected, keyword, cert_days, paused, created_at, status, failures, cert_notified, last_check, latency, error, cert_expires, info`

func scanMonitor(r scanner) (m Monitor, err error) {
	var paused, notified int64
	var info string
	err = r.Scan(&m.ID, &m.Name, &m.Kind, &m.Target, &m.Interval, &m.Timeout, &m.Retries, &m.Expected, &m.Keyword, &m.CertDays, &paused, &m.CreatedAt, &m.Status, &m.Failures, &notified, &m.LastCheck, &m.Latency, &m.Error, &m.CertExpires, &info)
	m.Paused, m.CertNotified, m.Info = paused == 1, notified == 1, json.RawMessage(info)
	return
}

func (s *Store) Monitors() ([]Monitor, error) {
	return collect(s, scanMonitor, `SELECT `+monitorCols+` FROM monitors ORDER BY created_at, name`)
}

func (s *Store) Monitor(id string) (Monitor, error) {
	return scanMonitor(s.db.QueryRow(s.q(`SELECT `+monitorCols+` FROM monitors WHERE id = ?`), id))
}

// SaveMonitor inserts or fully replaces a monitor.
func (s *Store) SaveMonitor(m Monitor) error {
	if len(m.Info) == 0 {
		m.Info = json.RawMessage("null")
	}
	return s.exec(`INSERT INTO monitors (`+monitorCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, kind = excluded.kind, target = excluded.target, interval_s = excluded.interval_s, timeout_s = excluded.timeout_s, retries = excluded.retries, expected = excluded.expected, keyword = excluded.keyword, cert_days = excluded.cert_days, paused = excluded.paused, status = excluded.status, failures = excluded.failures, cert_notified = excluded.cert_notified, last_check = excluded.last_check, latency = excluded.latency, error = excluded.error, cert_expires = excluded.cert_expires, info = excluded.info`,
		m.ID, m.Name, m.Kind, m.Target, m.Interval, m.Timeout, m.Retries, m.Expected, m.Keyword, m.CertDays, b2i(m.Paused), m.CreatedAt, m.Status, m.Failures, b2i(m.CertNotified), m.LastCheck, m.Latency, m.Error, m.CertExpires, string(m.Info))
}

func (s *Store) DeleteMonitor(id string) error {
	return s.deleteSubject(id, `DELETE FROM monitors WHERE id = ?`, `DELETE FROM checks WHERE monitor_id = ?`)
}

func (s *Store) AddCheck(monitorID string, ts int64, ok bool, latency int64) error {
	return s.exec(`INSERT INTO checks (monitor_id, ts, ok, latency) VALUES (?, ?, ?, ?) ON CONFLICT (monitor_id, ts) DO UPDATE SET ok = excluded.ok, latency = excluded.latency`, monitorID, ts, b2i(ok), latency)
}

// Beat summarises the checks of one time bucket. Latency is nil when all failed.
type Beat struct {
	T       int64    `json:"t"`
	OK      bool     `json:"ok"`
	Latency *float64 `json:"latency"`
}

func (s *Store) Beats(monitorID string, from, to, step int64) ([]Beat, error) {
	return collect(s, func(r scanner) (b Beat, err error) {
		var ok int64
		err = r.Scan(&b.T, &ok, &b.Latency)
		b.OK = ok == 1
		return
	}, `SELECT b, MIN(ok), AVG(lat) FROM (
		SELECT (ts / CAST(? AS BIGINT)) * CAST(? AS BIGINT) AS b, ok, CASE WHEN ok = 1 THEN CAST(latency AS DOUBLE PRECISION) END AS lat FROM checks WHERE monitor_id = ? AND ts >= ? AND ts < ?
	) x GROUP BY b ORDER BY b`, step, step, monitorID, from, to)
}

// ---- daily availability ----

type Day struct {
	Day   string `json:"day"`
	Total int64  `json:"total"`
	OK    int64  `json:"ok"`
}

func (s *Store) AddDaily(subjectID, day string, ok bool) error {
	return s.exec(`INSERT INTO daily (subject_id, day, total, ok) VALUES (?, ?, 1, ?) ON CONFLICT (subject_id, day) DO UPDATE SET total = daily.total + 1, ok = daily.ok + excluded.ok`, subjectID, day, b2i(ok))
}

func (s *Store) Daily(subjectID, since string) ([]Day, error) {
	return collect(s, func(r scanner) (d Day, err error) {
		err = r.Scan(&d.Day, &d.Total, &d.OK)
		return
	}, `SELECT day, total, ok FROM daily WHERE subject_id = ? AND day >= ? ORDER BY day`, subjectID, since)
}

// Uptime returns availability in percent, or nil without any data.
func (s *Store) Uptime(subjectID, since string) (*float64, error) {
	days, err := s.Daily(subjectID, since)
	if err != nil {
		return nil, err
	}
	return Percent(days), nil
}

func Percent(days []Day) *float64 {
	var total, ok int64
	for _, d := range days {
		total += d.Total
		ok += d.OK
	}
	if total == 0 {
		return nil
	}
	p := float64(ok) / float64(total) * 100
	return &p
}

// ---- incidents ----

type Incident struct {
	ID          string `json:"id"`
	SubjectKind string `json:"subjectKind"`
	SubjectID   string `json:"subjectId"`
	SubjectName string `json:"subjectName"`
	StartedAt   int64  `json:"startedAt"`
	EndedAt     int64  `json:"endedAt"`
	Reason      string `json:"reason"`
}

const incidentCols = `id, subject_kind, subject_id, subject_name, started_at, ended_at, reason`

func scanIncident(r scanner) (i Incident, err error) {
	err = r.Scan(&i.ID, &i.SubjectKind, &i.SubjectID, &i.SubjectName, &i.StartedAt, &i.EndedAt, &i.Reason)
	return
}

func (s *Store) OpenIncident(i Incident) error {
	return s.exec(`INSERT INTO incidents (`+incidentCols+`) VALUES (?, ?, ?, ?, ?, 0, ?)`, i.ID, i.SubjectKind, i.SubjectID, i.SubjectName, i.StartedAt, i.Reason)
}

// CloseIncident ends the open incident of a subject and returns it.
func (s *Store) CloseIncident(subjectID string, at int64) (*Incident, error) {
	i, err := scanIncident(s.db.QueryRow(s.q(`SELECT `+incidentCols+` FROM incidents WHERE subject_id = ? AND ended_at = 0 ORDER BY started_at DESC LIMIT 1`), subjectID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	i.EndedAt = max(at, i.StartedAt+1)
	return &i, s.exec(`UPDATE incidents SET ended_at = ? WHERE subject_id = ? AND ended_at = 0`, i.EndedAt, subjectID)
}

// Incidents returns those that overlap the time since the given moment, newest first.
func (s *Store) Incidents(since int64, limit int) ([]Incident, error) {
	return collect(s, scanIncident, `SELECT `+incidentCols+` FROM incidents WHERE ended_at = 0 OR ended_at >= ? ORDER BY started_at DESC LIMIT ?`, since, limit)
}

// ---- notification channels ----

// Channel never serialises its secret (webhook URL or bot token).
type Channel struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Secret    string `json:"-"`
	ChatID    string `json:"chatId"`
	Enabled   bool   `json:"enabled"`
	CreatedAt int64  `json:"createdAt"`
	LastSent  int64  `json:"lastSent"`
	LastError string `json:"lastError"`
}

const channelCols = `id, name, kind, secret, chat_id, enabled, created_at, last_sent, last_error`

func scanChannel(r scanner) (c Channel, err error) {
	var enabled int64
	err = r.Scan(&c.ID, &c.Name, &c.Kind, &c.Secret, &c.ChatID, &enabled, &c.CreatedAt, &c.LastSent, &c.LastError)
	c.Enabled = enabled == 1
	return
}

func (s *Store) Channels() ([]Channel, error) {
	return collect(s, scanChannel, `SELECT `+channelCols+` FROM channels ORDER BY created_at, name`)
}

func (s *Store) Channel(id string) (Channel, error) {
	return scanChannel(s.db.QueryRow(s.q(`SELECT `+channelCols+` FROM channels WHERE id = ?`), id))
}

func (s *Store) SaveChannel(c Channel) error {
	return s.exec(`INSERT INTO channels (`+channelCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, kind = excluded.kind, secret = excluded.secret, chat_id = excluded.chat_id, enabled = excluded.enabled`,
		c.ID, c.Name, c.Kind, c.Secret, c.ChatID, b2i(c.Enabled), c.CreatedAt, c.LastSent, c.LastError)
}

func (s *Store) ChannelResult(id string, sentAt int64, errText string) error {
	if errText != "" {
		return s.exec(`UPDATE channels SET last_error = ? WHERE id = ?`, errText, id)
	}
	return s.exec(`UPDATE channels SET last_error = '', last_sent = ? WHERE id = ?`, sentAt, id)
}

func (s *Store) DeleteChannel(id string) error {
	return s.execOne(`DELETE FROM channels WHERE id = ?`, id)
}

// ---- status pages ----

type StatusItem struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Label string `json:"label"`
}

type StatusPage struct {
	ID          string       `json:"id"`
	Slug        string       `json:"slug"`
	Title       string       `json:"title"`
	Description string       `json:"description"`
	CreatedAt   int64        `json:"createdAt"`
	Items       []StatusItem `json:"items"`
}

func scanPage(r scanner) (p StatusPage, err error) {
	err = r.Scan(&p.ID, &p.Slug, &p.Title, &p.Description, &p.CreatedAt)
	return
}

func (s *Store) items(pageID string) ([]StatusItem, error) {
	return collect(s, func(r scanner) (i StatusItem, err error) {
		err = r.Scan(&i.Kind, &i.ID, &i.Label)
		return
	}, `SELECT subject_kind, subject_id, label FROM status_items WHERE page_id = ? ORDER BY position`, pageID)
}

func (s *Store) StatusPages() ([]StatusPage, error) {
	pages, err := collect(s, scanPage, `SELECT id, slug, title, description, created_at FROM status_pages ORDER BY created_at, title`)
	for i := range pages {
		if pages[i].Items, err = s.items(pages[i].ID); err != nil {
			return nil, err
		}
	}
	return pages, err
}

func (s *Store) StatusPage(slug string) (StatusPage, error) {
	p, err := scanPage(s.db.QueryRow(s.q(`SELECT id, slug, title, description, created_at FROM status_pages WHERE slug = ?`), slug))
	if err == nil {
		p.Items, err = s.items(p.ID)
	}
	return p, err
}

func (s *Store) SaveStatusPage(p StatusPage) error {
	return s.tx(func(exec func(string, ...any) error) error {
		if err := exec(`INSERT INTO status_pages (id, slug, title, description, created_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET slug = excluded.slug, title = excluded.title, description = excluded.description`, p.ID, p.Slug, p.Title, p.Description, p.CreatedAt); err != nil {
			return err
		}
		if err := exec(`DELETE FROM status_items WHERE page_id = ?`, p.ID); err != nil {
			return err
		}
		for i, it := range p.Items {
			if err := exec(`INSERT INTO status_items (page_id, subject_kind, subject_id, label, position) VALUES (?, ?, ?, ?, ?)`, p.ID, it.Kind, it.ID, it.Label, i); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DeleteStatusPage(id string) error {
	return s.execOne(`DELETE FROM status_pages WHERE id = ?`, id)
}
