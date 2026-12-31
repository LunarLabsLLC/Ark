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

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/authority"
	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/runner"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/operator"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

var version = "dev"

var commands = map[string]func(context.Context) error{
	"engine-backup": func(ctx context.Context) error { return runner.Serve(ctx, engine.New(engine.Release()), engine.Backup) },
	"engine-check":  func(ctx context.Context) error { return runner.Serve(ctx, engine.New(engine.Release()), engine.Check) },
	"engine-create": func(ctx context.Context) error { return runner.Serve(ctx, engine.New(engine.Release()), engine.Create) },
	"make-agent-ca": makeAgentCA,
	"serve":         serve,
	"migrate":       migrate,
	"healthcheck":   healthcheck,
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
	records, forOperator := operator.Commands[name]
	if !known && !forOperator || known && len(args) > 1 {
		return fmt.Errorf("use one of: %s", strings.Join(names(), " "))
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if forOperator {
		return operate(ctx, records, args[1:])
	}
	return command(ctx)
}

func names() []string {
	return slices.Sorted(slices.Values(slices.Concat(slices.Collect(maps.Keys(commands)), slices.Collect(maps.Keys(operator.Commands)))))
}

func operate(ctx context.Context, command operator.Command, given []string) error {
	url, err := load(config.LoadOperator)
	if err != nil {
		return err
	}
	said, err := app.Operate(ctx, url, command, given)
	if err != nil {
		return err
	}
	fmt.Println(said)
	return nil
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

func makeAgentCA(context.Context) error {
	path, err := load(config.LoadAuthority)
	if err != nil {
		return err
	}
	pin, err := authority.Make(path)
	if err != nil {
		return err
	}
	fmt.Printf("The key is in the file. Copy it to a second place outside this machine.\nFingerprint: %s\n", pin)
	return nil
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
