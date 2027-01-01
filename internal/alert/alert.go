// Package alert decides when to notify and delivers the messages.
package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"nodepulse/internal/checks"
	"nodepulse/internal/store"
)

const (
	Pending = "pending"
	Up      = "up"
	Warn    = "warn"
	Down    = "down"
	Paused  = "paused"
)

type Event int

const (
	WentDown Event = iota + 1
	Recovered
	CertExpiring
)

type State struct {
	Status       string
	Failures     int64
	CertNotified bool
}

// Next applies one check result. A monitor goes down only after more than
// `retries` consecutive failures, and every event is emitted once per change.
func Next(s State, ok, certWarn bool, retries int64) (State, []Event) {
	var ev []Event
	if !ok {
		s.Failures++
		if s.Status != Down && s.Failures > retries {
			s.Status = Down
			ev = append(ev, WentDown)
		}
		return s, ev
	}
	if s.Status == Down {
		ev = append(ev, Recovered)
	}
	s.Failures, s.Status = 0, Up
	if certWarn {
		s.Status = Warn
		if !s.CertNotified {
			ev = append(ev, CertExpiring)
		}
	}
	s.CertNotified = certWarn
	return s, ev
}

type Message struct {
	Title string
	Body  string
	Color int
	At    time.Time
}

const (
	ColorDown = 0xFF6B6B
	ColorUp   = 0x4FD1A1
	ColorWarn = 0xF5C04E
	ColorInfo = 0x9A86F5
)

// Notifier sends messages in the background, one queue for all channels.
type Notifier struct {
	Store       *store.Store
	TelegramAPI string
	OnResult    func()
	hc          *http.Client
	wg          sync.WaitGroup
	backoff     time.Duration
}

func NewNotifier(s *store.Store, telegramAPI string) *Notifier {
	if telegramAPI == "" {
		telegramAPI = "https://api.telegram.org"
	}
	return &Notifier{Store: s, TelegramAPI: strings.TrimRight(telegramAPI, "/"), hc: &http.Client{Timeout: 10 * time.Second}, backoff: 2 * time.Second}
}

// Notify delivers to every enabled channel; failures are retried and recorded.
func (n *Notifier) Notify(m Message) {
	channels, err := n.Store.Channels()
	if err != nil {
		slog.Error("načtení kanálů", "chyba", err)
		return
	}
	for _, c := range channels {
		if !c.Enabled {
			continue
		}
		n.wg.Add(1)
		go func() {
			defer n.wg.Done()
			var err error
			for i := range 3 {
				if i > 0 {
					time.Sleep(n.backoff << i)
				}
				if err = n.Send(context.Background(), c, m); err == nil {
					break
				}
			}
			n.record(c, err)
		}()
	}
}

// Test sends one message right away and returns its result.
func (n *Notifier) Test(ctx context.Context, c store.Channel) error {
	err := n.Send(ctx, c, Message{Title: "Zkušební zpráva z NodePulse", Body: "Upozornění na tento kanál fungují.", Color: ColorInfo, At: time.Now()})
	n.record(c, err)
	return err
}

func (n *Notifier) record(c store.Channel, err error) {
	text := ""
	if err != nil {
		text = err.Error()
		slog.Warn("upozornění se nepodařilo odeslat", "kanál", c.Name, "chyba", text)
	}
	if err := n.Store.ChannelResult(c.ID, time.Now().Unix(), text); err != nil {
		slog.Error("uložení výsledku upozornění", "chyba", err)
	}
	if n.OnResult != nil {
		n.OnResult()
	}
}

// Wait blocks until running deliveries finish or ctx ends.
func (n *Notifier) Wait(ctx context.Context) {
	done := make(chan struct{})
	go func() { n.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (n *Notifier) Send(ctx context.Context, c store.Channel, m Message) error {
	var endpoint string
	var payload any
	switch c.Kind {
	case "discord":
		endpoint = c.Secret
		payload = map[string]any{
			"username":         "NodePulse",
			"allowed_mentions": map[string]any{"parse": []string{}},
			"embeds":           []any{map[string]any{"title": m.Title, "description": m.Body, "color": m.Color, "timestamp": m.At.UTC().Format(time.RFC3339)}},
		}
	case "telegram":
		endpoint = n.TelegramAPI + "/bot" + c.Secret + "/sendMessage"
		payload = map[string]any{"chat_id": c.ChatID, "text": m.Title + "\n" + m.Body, "disable_web_page_preview": true}
	default:
		return errors.New("neznámý typ kanálu")
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
	if err != nil {
		return errors.New("neplatná adresa nebo token")
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := n.hc.Do(req)
	if err != nil {
		return errors.New(checks.Explain(err)) // drops the URL, which contains the secret
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct{ Message, Description string }
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
		service := map[string]string{"discord": "Discord", "telegram": "Telegram"}[c.Kind]
		return fmt.Errorf("%s odpověděl %d %s", service, res.StatusCode, strings.TrimSpace(e.Message+e.Description))
	}
	return nil
}
