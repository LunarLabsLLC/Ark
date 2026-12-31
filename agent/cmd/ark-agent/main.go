package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/LunarLabsLLC/Ark/agent/internal/daemon"
	"github.com/LunarLabsLLC/Ark/agent/internal/enrollment"
	"github.com/LunarLabsLLC/Ark/agent/internal/policy"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const (
	folder = "/var/lib/ark-agent"
	ended  = 78
)

var version = "dev"

func main() {
	err := run(os.Args[1:], engine.New(engine.Release()))
	if err == nil {
		return
	}
	fmt.Fprintln(os.Stderr, "ark-agent:", err)
	if errors.Is(err, daemon.ErrEnded) {
		os.Exit(ended)
	}
	os.Exit(1)
}

func run(args []string, programs engine.Engine) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	options := daemon.Options{
		Folder: folder, Policy: policy.Path, Root: policy.Root, Proc: "/proc", Isolation: "/run/ark-engine-agent.sock", Status: "/run/ark-agent/status.json",
		Version: version, Log: slog.New(slog.NewTextHandler(os.Stderr, nil)),
	}
	if len(args) > 0 && args[0] == "enroll" {
		return enrollment.Command(ctx, folder, args[1:], os.Stdout)
	}
	if len(args) == 1 {
		switch args[0] {
		case "run":
			return daemon.Run(ctx, options)
		case "status":
			if err := enrollment.BecomeOwner(folder); err != nil {
				return err
			}
			return daemon.Show(options, os.Stdout)
		case "isolation":
			return daemon.AnswerIsolation(string(programs.Ready(engine.Backup)))
		case "version":
			fmt.Println(version)
			return nil
		}
	}
	return errors.New("use one of: enroll isolation run status version")
}
