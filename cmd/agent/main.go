//go:build linux

// Command agent sends metrics of this machine to a NodePulse server.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"nodepulse/internal/agent"
)

var version = "dev"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	var cfg agent.Config
	var control string
	flag.StringVar(&cfg.Server, "server", env("NODEPULSE_SERVER", ""), "NodePulse server address")
	flag.StringVar(&cfg.Token, "token", env("NODEPULSE_TOKEN", ""), "server token")
	flag.StringVar(&cfg.TokenFile, "token-file", env("NODEPULSE_TOKEN_FILE", ""), "file with the token")
	flag.StringVar(&cfg.Root, "root", env("NODEPULSE_HOST_ROOT", "/"), "root of the host filesystem")
	flag.StringVar(&cfg.Socket, "docker-socket", env("NODEPULSE_DOCKER_SOCKET", "/var/run/docker.sock"), "cesta k Docker socketu")
	flag.StringVar(&control, "docker-control", env("NODEPULSE_DOCKER_CONTROL", "false"), "allow starting, stopping and restarting containers (true/false)")
	flag.DurationVar(&cfg.Interval, "interval", 3*time.Second, "measurement interval")
	showVersion := flag.Bool("version", false, "vypsat verzi")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	cfg.Control, cfg.Version = control == "true" || control == "1", version
	if cfg.Server == "" || (cfg.Token == "" && cfg.TokenFile == "") || cfg.Interval < time.Second {
		fmt.Fprintln(os.Stderr, "Pass --server and --token (interval at least 1s).")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := agent.Run(ctx, cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
