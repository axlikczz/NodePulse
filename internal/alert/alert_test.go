package alert

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nodepulse/internal/store"
)

func TestNext(t *testing.T) {
	type step struct {
		ok, warn bool
		status   string
		events   []Event
	}
	for name, tc := range map[string]struct {
		retries int64
		steps   []step
	}{
		"first success is silent": {2, []step{{true, false, Up, nil}}},
		"down only after retries, once, then recovered once": {2, []step{
			{true, false, Up, nil}, {false, false, Up, nil}, {false, false, Up, nil},
			{false, false, Down, []Event{WentDown}}, {false, false, Down, nil},
			{true, false, Up, []Event{Recovered}}, {true, false, Up, nil},
		}},
		"a success resets the counter": {1, []step{{false, false, Pending, nil}, {true, false, Up, nil}, {false, false, Up, nil}, {false, false, Down, []Event{WentDown}}}},
		"no retries":                   {0, []step{{false, false, Down, []Event{WentDown}}}},
		"certificate warns once until renewed": {0, []step{
			{true, true, Warn, []Event{CertExpiring}}, {true, true, Warn, nil},
			{false, false, Down, []Event{WentDown}}, {true, true, Warn, []Event{Recovered}},
			{true, false, Up, nil}, {true, true, Warn, []Event{CertExpiring}},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			s := State{Status: Pending}
			for i, st := range tc.steps {
				var ev []Event
				s, ev = Next(s, st.ok, st.warn, tc.retries)
				if s.Status != st.status || !reflect.DeepEqual(ev, st.events) {
					t.Fatalf("step %d: got %s %v, want %s %v", i, s.Status, ev, st.status, st.events)
				}
			}
		})
	}
}

func TestDelivery(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var calls atomic.Int32
	bodies := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/flaky" && calls.Add(1) < 3 {
			w.WriteHeader(500)
			return
		}
		if strings.Contains(r.URL.Path, "bad") {
			w.WriteHeader(404)
			io.WriteString(w, `{"description":"Not Found"}`)
			return
		}
		bodies <- r.URL.Path + " " + string(b)
	}))
	defer srv.Close()
	n := NewNotifier(st, srv.URL)
	n.backoff = time.Millisecond
	_ = st.SaveChannel(store.Channel{ID: "d", Name: "d", Kind: "discord", Secret: srv.URL + "/flaky", Enabled: true})
	_ = st.SaveChannel(store.Channel{ID: "off", Name: "off", Kind: "discord", Secret: srv.URL + "/off"})
	n.Notify(Message{Title: "Výpadek: web", Body: "b", Color: ColorDown, At: time.Now()})
	n.Wait(context.Background())
	if calls.Load() != 3 || len(bodies) != 1 {
		t.Fatalf("expected two retries and one delivery, got %d calls, %d bodies", calls.Load(), len(bodies))
	}
	var d struct {
		Embeds []struct{ Title string } `json:"embeds"`
	}
	_ = json.Unmarshal([]byte(strings.TrimPrefix(<-bodies, "/flaky ")), &d)
	if len(d.Embeds) != 1 || d.Embeds[0].Title != "Výpadek: web" {
		t.Fatalf("bad discord payload %+v", d)
	}
	tg := store.Channel{Kind: "telegram", Secret: "1:tok", ChatID: "-42"}
	if err := n.Send(context.Background(), tg, Message{Title: "A", Body: "B", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if got := <-bodies; !strings.HasPrefix(got, "/bot1:tok/sendMessage") || !strings.Contains(got, `"chat_id":"-42"`) {
		t.Fatal(got)
	}
	tg.Secret = "bad-secret"
	if err := n.Send(context.Background(), tg, Message{At: time.Now()}); err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "404") {
		t.Fatal(err)
	}
	srv.Close()
	if err := n.Send(context.Background(), tg, Message{At: time.Now()}); err == nil || strings.Contains(err.Error(), "secret") {
		t.Fatal("the error must not leak the token:", err)
	}
}
