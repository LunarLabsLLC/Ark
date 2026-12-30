package main

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
)

var version = "dev"

var commands = map[string]func(context.Context) error{
	"serve":       serve,
	"migrate":     migrate,
	"healthcheck": healthcheck,
	"version": func(context.Context) error {
		fmt.Println(version)
		return nil
	},
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ark-server:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	name := "serve"
	if len(args) > 0 {
		name = args[0]
	}
	command, known := commands[name]
	if !known || len(args) > 1 {
		return fmt.Errorf("use one of: %s", strings.Join(slices.Sorted(maps.Keys(commands)), " "))
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return command(ctx)
}

func load[T any](read func(func(string) (string, bool)) (T, error)) (T, error) {
	cfg, err := read(os.LookupEnv)
	if err != nil {
		return cfg, fmt.Errorf("configuration is not valid:\n%w", err)
	}
	return cfg, nil
}

func logger() *slog.Logger { return slog.New(slog.NewJSONHandler(os.Stdout, nil)) }

func serve(ctx context.Context) error {
	cfg, err := load(config.Load)
	if err != nil {
		return err
	}
	return app.Run(ctx, cfg, logger(), version)
}

func migrate(ctx context.Context) error {
	cfg, err := load(config.LoadMigration)
	if err != nil {
		return err
	}
	return app.Migrate(ctx, cfg, logger())
}

func healthcheck(ctx context.Context) error {
	cfg, err := load(config.Load)
	if err != nil {
		return err
	}
	host, port, err := net.SplitHostPort(cfg.HTTPAddr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host == "" || ip.IsUnspecified() {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", nil)
	if err != nil {
		return err
	}
	client := http.Client{Transport: &http.Transport{}}
	response, err := client.Do(request)
	if err != nil {
		return fault.Wrap("reach the server", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("health check answered %d", response.StatusCode)
	}
	return nil
}
