// Package store persists everything in SQLite or PostgreSQL.
//
// Queries are written once with "?" placeholders. Timestamps are unix seconds
// and booleans are 0/1 integers, so both databases behave the same.
package store

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

var ErrNotFound = sql.ErrNoRows

type Store struct {
	db *sql.DB
	pg bool
}

// Open accepts a postgres:// URL or a path to an SQLite file.
func Open(dsn string) (*Store, error) {
	s := &Store{pg: strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")}
	var err error
	if s.pg {
		s.db, err = sql.Open("pgx", dsn)
		if err == nil {
			s.db.SetMaxOpenConns(12)
			s.db.SetConnMaxIdleTime(5 * time.Minute)
		}
	} else {
		q := url.Values{"_pragma": {"journal_mode(WAL)", "busy_timeout(5000)", "synchronous(NORMAL)", "foreign_keys(1)"}}
		s.db, err = sql.Open("sqlite", "file:"+(&url.URL{Path: dsn}).EscapedPath()+"?"+q.Encode())
		if err == nil {
			s.db.SetMaxOpenConns(1)
		}
	}
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(30 * time.Second)
	for {
		err = s.db.Ping()
		if err == nil || !s.pg || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Second)
	}
	if err == nil {
		err = s.migrate()
	}
	if err != nil {
		s.db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ping(ctx context.Context) error { return s.db.PingContext(ctx) }

func (s *Store) q(query string) string {
	if !s.pg {
		return query
	}
	var b strings.Builder
	n := 0
	for _, r := range query {
		if r == '?' {
			n++
			b.WriteString("$" + strconv.Itoa(n))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *Store) exec(query string, args ...any) error {
	_, err := s.db.Exec(s.q(query), args...)
	return err
}

// execOne reports ErrNotFound when no row was changed.
func (s *Store) execOne(query string, args ...any) error {
	res, err := s.db.Exec(s.q(query), args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) tx(fn func(exec func(string, ...any) error) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(func(q string, a ...any) error { _, err := tx.Exec(s.q(q), a...); return err }); err != nil {
		return err
	}
	return tx.Commit()
}

type scanner interface{ Scan(...any) error }

// collect reads all rows before returning, so the single SQLite connection is
// free again for the next query.
func collect[T any](s *Store, scan func(scanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := s.db.Query(s.q(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

var migrations = [][]string{{
	`CREATE TABLE users (id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, created_at BIGINT NOT NULL)`,
	`CREATE TABLE sessions (token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE, expires_at BIGINT NOT NULL)`,
	`CREATE TABLE servers (id TEXT PRIMARY KEY, name TEXT NOT NULL, token_hash TEXT NOT NULL UNIQUE, created_at BIGINT NOT NULL, last_seen BIGINT NOT NULL, status TEXT NOT NULL, host TEXT NOT NULL, last TEXT NOT NULL)`,
	`CREATE TABLE metrics (server_id TEXT NOT NULL, ts BIGINT NOT NULL, cpu DOUBLE PRECISION NOT NULL, mem DOUBLE PRECISION NOT NULL, disk DOUBLE PRECISION NOT NULL, rx DOUBLE PRECISION NOT NULL, tx DOUBLE PRECISION NOT NULL, load1 DOUBLE PRECISION NOT NULL, temp DOUBLE PRECISION, PRIMARY KEY (server_id, ts))`,
	`CREATE INDEX metrics_ts ON metrics (ts)`,
	`CREATE TABLE monitors (id TEXT PRIMARY KEY, name TEXT NOT NULL, kind TEXT NOT NULL, target TEXT NOT NULL, interval_s BIGINT NOT NULL, timeout_s BIGINT NOT NULL, retries BIGINT NOT NULL, expected TEXT NOT NULL, keyword TEXT NOT NULL, cert_days BIGINT NOT NULL, paused BIGINT NOT NULL, created_at BIGINT NOT NULL, status TEXT NOT NULL, failures BIGINT NOT NULL, cert_notified BIGINT NOT NULL, last_check BIGINT NOT NULL, latency BIGINT NOT NULL, error TEXT NOT NULL, cert_expires BIGINT NOT NULL, info TEXT NOT NULL)`,
	`CREATE TABLE checks (monitor_id TEXT NOT NULL, ts BIGINT NOT NULL, ok BIGINT NOT NULL, latency BIGINT NOT NULL, PRIMARY KEY (monitor_id, ts))`,
	`CREATE INDEX checks_ts ON checks (ts)`,
	`CREATE TABLE daily (subject_id TEXT NOT NULL, day TEXT NOT NULL, total BIGINT NOT NULL, ok BIGINT NOT NULL, PRIMARY KEY (subject_id, day))`,
	`CREATE TABLE incidents (id TEXT PRIMARY KEY, subject_kind TEXT NOT NULL, subject_id TEXT NOT NULL, subject_name TEXT NOT NULL, started_at BIGINT NOT NULL, ended_at BIGINT NOT NULL, reason TEXT NOT NULL)`,
	`CREATE INDEX incidents_started ON incidents (started_at)`,
	`CREATE TABLE channels (id TEXT PRIMARY KEY, name TEXT NOT NULL, kind TEXT NOT NULL, secret TEXT NOT NULL, chat_id TEXT NOT NULL, enabled BIGINT NOT NULL, created_at BIGINT NOT NULL, last_sent BIGINT NOT NULL, last_error TEXT NOT NULL)`,
	`CREATE TABLE status_pages (id TEXT PRIMARY KEY, slug TEXT NOT NULL UNIQUE, title TEXT NOT NULL, description TEXT NOT NULL, created_at BIGINT NOT NULL)`,
	`CREATE TABLE status_items (page_id TEXT NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE, subject_kind TEXT NOT NULL, subject_id TEXT NOT NULL, label TEXT NOT NULL, position BIGINT NOT NULL, PRIMARY KEY (page_id, subject_id))`,
}}

func (s *Store) migrate() error {
	if err := s.exec(`CREATE TABLE IF NOT EXISTS settings (name TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		return err
	}
	v, err := s.Setting("schema")
	if err != nil {
		return err
	}
	have, _ := strconv.Atoi(v)
	for i := have; i < len(migrations); i++ {
		err := s.tx(func(exec func(string, ...any) error) error {
			for _, m := range migrations[i] {
				if err := exec(m); err != nil {
					return err
				}
			}
			return exec(setSetting, "schema", strconv.Itoa(i+1))
		})
		if err != nil {
			return fmt.Errorf("migrace %d: %w", i+1, err)
		}
	}
	return nil
}

const setSetting = `INSERT INTO settings (name, value) VALUES (?, ?) ON CONFLICT (name) DO UPDATE SET value = excluded.value`

// Setting returns an empty string for a missing key.
func (s *Store) Setting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(s.q(`SELECT value FROM settings WHERE name = ?`), key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

func (s *Store) SetSetting(key, value string) error { return s.exec(setSetting, key, value) }

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// Prune deletes samples older than the cutoff, expired sessions and day totals older than a year.
func (s *Store) Prune(cutoff, now time.Time) error {
	for _, d := range []struct {
		q string
		a any
	}{
		{`DELETE FROM metrics WHERE ts < ?`, cutoff.Unix()},
		{`DELETE FROM checks WHERE ts < ?`, cutoff.Unix()},
		{`DELETE FROM sessions WHERE expires_at < ?`, now.Unix()},
		{`DELETE FROM daily WHERE day < ?`, now.AddDate(-1, 0, 0).Format(time.DateOnly)},
	} {
		if err := s.exec(d.q, d.a); err != nil {
			return err
		}
	}
	return nil
}
