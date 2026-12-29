package app

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry"
	"github.com/LunarLabsLLC/Ark/backend/internal/webapp"
)

const drainTimeout = 30 * time.Second

type App struct {
	API     *router.Router
	Metrics *router.Router
	cfg     config.Config
	log     *slog.Logger
	version string
	drain   time.Duration
}

func Run(ctx context.Context, cfg config.Config, log *slog.Logger, version string) error {
	if err := prepareDataDir(cfg.DataDir); err != nil {
		return err
	}
	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	a, err := Build(ctx, cfg, pool, log, version)
	if err != nil {
		return err
	}
	return a.Serve(ctx)
}

func prepareDataDir(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return fault.Wrap("make the data directory", err)
	}
	probe, err := os.CreateTemp(path, ".writable-*")
	if err != nil {
		return fault.Wrap("write to the data directory", err)
	}
	return fault.Wrap("write to the data directory", errors.Join(probe.Close(), os.Remove(probe.Name())))
}

func Build(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, log *slog.Logger, version string) (*App, error) {
	applied, err := database.Migrate(ctx, pool)
	if err != nil {
		return nil, err
	}
	if len(applied) > 0 {
		log.InfoContext(ctx, "applied migrations", "names", applied)
	}
	files, err := webapp.Files()
	if err != nil {
		return nil, err
	}
	reg := telemetry.NewRegistry(pool, version)
	options := router.Options{Log: log, Durations: telemetry.NewRequestDurations(reg), TrustedProxies: cfg.TrustedProxies}
	ready := func(ctx context.Context) error {
		err := pool.Ping(ctx)
		if err != nil {
			log.WarnContext(ctx, "not ready", "cause", fault.Describe(err))
		}
		return err
	}
	api, err := router.New(httpapi.Routes(ready, webapp.Handler(files)), options)
	if err != nil {
		return nil, err
	}
	metrics, err := router.New(httpapi.MetricsRoutes(reg), options)
	if err != nil {
		return nil, err
	}
	return &App{API: api, Metrics: metrics, cfg: cfg, log: log, version: version, drain: drainTimeout}, nil
}

func (a *App) Serve(ctx context.Context) error {
	group, ctx := errgroup.WithContext(ctx)
	for _, listen := range []struct {
		name, addr string
		handler    http.Handler
	}{{"api", a.cfg.HTTPAddr, a.API}, {"metrics", a.cfg.MetricsAddr, a.Metrics}} {
		group.Go(func() error {
			listener, err := new(net.ListenConfig).Listen(ctx, "tcp", listen.addr)
			if err != nil {
				return fault.Wrap("listen for "+listen.name, err)
			}
			a.log.InfoContext(ctx, "listening", "server", listen.name, "addr", listener.Addr().String(), "version", a.version)
			return a.serve(ctx, listener, listen.handler)
		})
	}
	return group.Wait()
}

func (a *App) serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{
		Handler:                      handler,
		ReadHeaderTimeout:            10 * time.Second,
		ReadTimeout:                  30 * time.Second,
		WriteTimeout:                 time.Minute,
		IdleTimeout:                  2 * time.Minute,
		MaxHeaderBytes:               64 << 10,
		DisableGeneralOptionsHandler: true,
	}
	drained := make(chan error, 1)
	stop := context.AfterFunc(ctx, func() {
		drain, cancel := context.WithTimeout(context.WithoutCancel(ctx), a.drain)
		defer cancel()
		err := server.Shutdown(drain)
		if err != nil {
			_ = server.Close()
		}
		drained <- fault.Wrap("finish the open requests", err)
	})
	defer stop()
	if err := router.Serve(server, listener, a.log); !errors.Is(err, http.ErrServerClosed) {
		return fault.Wrap("serve", err)
	}
	return <-drained
}
