// Command server runs the NodePulse dashboard, API and monitor scheduler.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata"

	"nodepulse/internal/server"
	"nodepulse/internal/store"
)

var version = "dev"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def, least int) int {
	if v := os.Getenv(key); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < least {
			slog.Error("invalid number in configuration", "variable", key, "value", v)
			os.Exit(2)
		}
		return n
	}
	return def
}

func main() {
	healthcheck := flag.Bool("healthcheck", false, "check the running server and exit")
	flag.Parse()
	addr := env("NODEPULSE_LISTEN", ":8080")
	if *healthcheck {
		res, err := (&http.Client{Timeout: 3 * time.Second}).Get("http://127.0.0.1" + addr[len(addr)-len(port(addr)):] + "/healthz")
		if err != nil || res.StatusCode != 200 {
			os.Exit(1)
		}
		return
	}
	if err := run(addr); err != nil {
		fmt.Fprintln(os.Stderr, "NodePulse nejde spustit:", err)
		os.Exit(1)
	}
}

func port(addr string) string {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[i:]
		}
	}
	return addr
}

func run(addr string) error {
	st, err := store.Open(env("DATABASE_URL", "nodepulse.db"))
	if err != nil {
		return err
	}
	defer st.Close()
	app, err := server.New(server.Config{
		WebDir:         env("NODEPULSE_WEB_DIR", "web/out"),
		AgentDir:       env("NODEPULSE_AGENT_DIR", "dist"),
		LocalTokenFile: os.Getenv("NODEPULSE_LOCAL_TOKEN_FILE"),
		TelegramAPI:    os.Getenv("NODEPULSE_TELEGRAM_API"),
		Version:        version,
		OfflineAfter:   time.Duration(envInt("NODEPULSE_OFFLINE_AFTER", 30, 1)) * time.Second,
		DiskLimit:      float64(envInt("NODEPULSE_DISK_LIMIT", 90, 0)),
		Retention:      time.Duration(envInt("NODEPULSE_RETENTION_DAYS", 30, 1)) * 24 * time.Hour,
	}, st)
	if err != nil {
		return err
	}
	if err := app.Start(); err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: app.Handler(), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("NodePulse is running", "address", addr, "version", version)
	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}
	sctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	app.Close(sctx)
	_ = srv.Shutdown(sctx)
	return nil
}
