//go:build linux

package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"

	"nodepulse/internal/protocol"
)

type Config struct {
	Server    string
	Token     string
	TokenFile string
	Root      string
	Socket    string
	Control   bool
	Interval  time.Duration
	Version   string
}

var errUnauthorized = errors.New("the server rejected the token")

// Run keeps the agent connected until ctx is cancelled.
func Run(ctx context.Context, cfg Config) error {
	endpoint, err := wsURL(cfg.Server)
	if err != nil {
		return err
	}
	col := &Collector{Root: cfg.Root}
	docker := NewDocker(cfg.Socket)
	backoff := time.Second
	for {
		started := time.Now()
		err := session(ctx, cfg, endpoint, col, docker)
		if ctx.Err() != nil {
			return nil
		}
		if time.Since(started) > time.Minute {
			backoff = time.Second
		}
		wait := backoff + rand.N(backoff/2+1)
		if errors.Is(err, errUnauthorized) {
			wait = 30 * time.Second
		}
		slog.Warn("connection to the server lost", "error", err, "retry in", wait.Round(time.Millisecond))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func wsURL(s string) (string, error) {
	u, err := url.Parse(strings.TrimRight(s, "/"))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid server address %q, expected for example http://192.168.1.10:8080", s)
	}
	switch u.Scheme {
	case "http", "ws":
		u.Scheme = "ws"
	case "https", "wss":
		u.Scheme = "wss"
	default:
		return "", fmt.Errorf("the server address must start with http:// or https://")
	}
	u.Path += "/api/agent/ws"
	return u.String(), nil
}

func token(cfg Config) (string, error) {
	if cfg.Token != "" {
		return cfg.Token, nil
	}
	b, err := os.ReadFile(cfg.TokenFile)
	if err != nil {
		return "", fmt.Errorf("waiting for the token: %w", err)
	}
	if t := strings.TrimSpace(string(b)); t != "" {
		return t, nil
	}
	return "", errors.New("the token file is empty")
}

func session(parent context.Context, cfg Config, endpoint string, col *Collector, docker *Docker) error {
	tok, err := token(cfg)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)

	dialCtx, dialCancel := context.WithTimeout(ctx, 15*time.Second)
	conn, res, err := websocket.Dial(dialCtx, endpoint, &websocket.DialOptions{HTTPHeader: http.Header{"Authorization": {"Bearer " + tok}}})
	dialCancel()
	if err != nil {
		if res != nil && res.StatusCode == http.StatusUnauthorized {
			return errUnauthorized
		}
		return err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 16)

	send := func(m protocol.Message) error {
		b, err := json.Marshal(m)
		if err != nil {
			return err
		}
		wctx, c := context.WithTimeout(ctx, 10*time.Second)
		defer c()
		return conn.Write(wctx, websocket.MessageText, b)
	}

	hasDocker := docker.Available(ctx)
	hello := func() error {
		h := col.Host()
		h.AgentVersion, h.Docker, h.Control = cfg.Version, hasDocker, hasDocker && cfg.Control
		return send(protocol.Message{Type: protocol.TypeHello, Host: &h})
	}
	if err := hello(); err != nil {
		return err
	}
	slog.Info("connected", "server", cfg.Server, "docker", hasDocker, "control", hasDocker && cfg.Control)

	refresh := make(chan struct{}, 1)

	// commands from the server
	go func() {
		for {
			_, b, err := conn.Read(ctx)
			if err != nil {
				cancel(err)
				return
			}
			var m protocol.Message
			if json.Unmarshal(b, &m) != nil || m.Type != protocol.TypeCommand || m.Command == nil {
				continue
			}
			go func(c protocol.Command) {
				r := protocol.Result{ID: c.ID}
				if !cfg.Control {
					r.Error = "container control is not enabled on the agent"
				} else if err := docker.Action(ctx, c.Container, c.Action); err != nil {
					r.Error = err.Error()
				}
				slog.Info("command", "action", c.Action, "container", c.Container, "error", r.Error)
				_ = send(protocol.Message{Type: protocol.TypeResult, Result: &r})
				select {
				case refresh <- struct{}{}:
				default:
				}
			}(*m.Command)
		}
	}()

	// detects a server that vanished without closing the connection
	go func() {
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				pctx, c := context.WithTimeout(ctx, 10*time.Second)
				err := conn.Ping(pctx)
				c()
				if err != nil {
					cancel(err)
					return
				}
			}
		}
	}()

	// containers
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			now := docker.Available(ctx)
			if now != hasDocker && ctx.Err() == nil {
				hasDocker = now
				_ = hello()
			}
			if now {
				if list, err := docker.Containers(ctx); err == nil {
					_ = send(protocol.Message{Type: protocol.TypeContainers, Containers: list})
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			case <-refresh:
			}
		}
	}()

	col.Prime()
	t := time.NewTicker(cfg.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-t.C:
			m := col.Sample()
			if err := send(protocol.Message{Type: protocol.TypeMetrics, Metrics: &m}); err != nil {
				return err
			}
		}
	}
}
