package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"nodepulse/internal/store"
)

const (
	cookieName = "nodepulse_session"
	sessionTTL = 30 * 24 * time.Hour
)

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails since Go 1.24
	return hex.EncodeToString(b)
}

func randomID() string    { return randomHex(8) }
func randomToken() string { return randomHex(24) }

// hashToken is enough for random 192-bit tokens; passwords use bcrypt.
func hashToken(t string) string {
	s := sha256.Sum256([]byte(t))
	return hex.EncodeToString(s[:])
}

type limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

// allow permits ten failed sign-ins per address in ten minutes.
func (l *limiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-10 * time.Minute)
	for k, v := range l.hits {
		for len(v) > 0 && v[0].Before(cut) {
			v = v[1:]
		}
		if len(v) == 0 {
			delete(l.hits, k)
		} else {
			l.hits[k] = v
		}
	}
	return len(l.hits[ip]) < 10
}

func (l *limiter) fail(ip string) {
	l.mu.Lock()
	l.hits[ip] = append(l.hits[ip], time.Now())
	l.mu.Unlock()
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true // not a browser cross-site request
	}
	u, err := url.Parse(o)
	return err == nil && u.Host != "" && (strings.EqualFold(u.Host, r.Host) || strings.EqualFold(u.Host, r.Header.Get("X-Forwarded-Host")))
}

type ctxKey struct{}

func (a *App) user(r *http.Request) (store.User, string, error) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return store.User{}, "", store.ErrNotFound
	}
	h := hashToken(c.Value)
	u, err := a.st.UserBySession(h, time.Now())
	return u, h, err
}

// auth requires a session and, for changes, a same-origin request.
func (a *App) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, _, err := a.user(r)
		if errors.Is(err, store.ErrNotFound) {
			fail(w, http.StatusUnauthorized, "Please sign in.")
			return
		}
		if err != nil {
			internal(w, err)
			return
		}
		if (r.Method != http.MethodGet || r.Header.Get("Upgrade") != "") && !sameOrigin(r) {
			fail(w, http.StatusForbidden, "The request came from another origin. Behind a reverse proxy, forward the Host header.")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	}
}

func (a *App) signIn(w http.ResponseWriter, r *http.Request, u store.User) {
	tok := randomToken()
	if err := a.st.CreateSession(hashToken(tok), u.ID, time.Now().Add(sessionTTL)); err != nil {
		internal(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds()), Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
	reply(w, map[string]any{"user": u})
}

func (a *App) session(w http.ResponseWriter, r *http.Request) {
	has, err := a.st.HasUser()
	if err != nil {
		internal(w, err)
		return
	}
	out := map[string]any{"setupRequired": !has, "user": nil, "version": a.cfg.Version}
	if u, _, err := a.user(r); err == nil {
		out["user"] = u
	}
	reply(w, out)
}

type credentials struct{ Username, Password string }

func checkPassword(p string) string {
	if len([]rune(p)) < 10 {
		return "The password must have at least 10 characters."
	}
	if len(p) > 72 {
		return "The password can have at most 72 bytes."
	}
	return ""
}

func (a *App) setup(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	a.setupMu.Lock()
	defer a.setupMu.Unlock()
	if has, err := a.st.HasUser(); err != nil {
		internal(w, err)
		return
	} else if has {
		fail(w, http.StatusConflict, "The admin account already exists. Please sign in.")
		return
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username == "" || len(in.Username) > 64 {
		fail(w, 400, "Enter a username of up to 64 characters.")
		return
	}
	if msg := checkPassword(in.Password); msg != "" {
		fail(w, 400, msg)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		internal(w, err)
		return
	}
	u := store.User{ID: randomID(), Username: in.Username, Hash: string(hash)}
	if err := a.st.CreateUser(u); err != nil {
		internal(w, err)
		return
	}
	a.signIn(w, r, u)
}

// dummyHash keeps the response time equal for unknown user names.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("nodepulse"), bcrypt.DefaultCost)

func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if !decode(w, r, &in) {
		return
	}
	ip := clientIP(r)
	if !a.limit.allow(ip) {
		fail(w, http.StatusTooManyRequests, "Too many attempts. Try again in ten minutes.")
		return
	}
	u, err := a.st.UserByName(strings.TrimSpace(in.Username))
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		internal(w, err)
		return
	}
	hash := []byte(u.Hash)
	if err != nil {
		hash = dummyHash
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(in.Password)) != nil || err != nil {
		a.limit.fail(ip)
		fail(w, http.StatusUnauthorized, "Wrong username or password.")
		return
	}
	a.signIn(w, r, u)
}

func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	if _, h, err := a.user(r); err == nil {
		_ = a.st.DeleteSession(h)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", HttpOnly: true, MaxAge: -1})
	reply(w, map[string]any{})
}

func (a *App) password(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, Next string }
	if !decode(w, r, &in) {
		return
	}
	u, session, err := a.user(r)
	if err != nil {
		internal(w, err)
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(in.Current)) != nil {
		fail(w, 400, "The current password is wrong.")
		return
	}
	if msg := checkPassword(in.Next); msg != "" {
		fail(w, 400, msg)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Next), bcrypt.DefaultCost)
	if err == nil {
		err = a.st.SetPassword(u.ID, string(hash), session)
	}
	if err != nil {
		internal(w, err)
		return
	}
	reply(w, map[string]any{})
}
