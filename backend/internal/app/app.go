package app

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/instance"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/passkeys"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/providers"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/twostep"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/worker"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/gate"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/kit"
	"github.com/LunarLabsLLC/Ark/backend/internal/runner"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/operator"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
	"github.com/LunarLabsLLC/Ark/backend/internal/webapp"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const (
	drainTimeout = 30 * time.Second
	sweepPause   = time.Minute
)

type App struct {
	API     *router.Router
	Metrics *router.Router
	cfg     config.Config
	log     *slog.Logger
	version string
	drain   time.Duration
	sweep   func(context.Context) error
	pause   time.Duration
	worker  *worker.Worker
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
	a, err := Build(ctx, cfg, pool, egress.Internet(), log, version)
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

func Migrate(ctx context.Context, cfg config.Migration, log *slog.Logger) error {
	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	application, err := database.UserOf(cfg.ApplicationURL)
	if err != nil {
		return err
	}
	applied, err := database.Migrate(ctx, pool, func(tx pgx.Tx) error {
		if err := authz.SyncBuiltInRoles(ctx, tx); err != nil {
			return err
		}
		return database.GrantRights(ctx, tx, application)
	})
	if err != nil {
		return err
	}
	log.InfoContext(ctx, "the database is ready", "applied", applied)
	return nil
}

func Operate(ctx context.Context, databaseURL secret.Secret, command operator.Command, given []string) (said string, err error) {
	pool, err := database.Connect(ctx, databaseURL)
	if err != nil {
		return "", err
	}
	defer pool.Close()
	return command.Run(ctx, pool, given)
}

type restic struct {
	gate  gate.Gate
	start func(context.Context, runner.Job, egress.Network, egress.Rules) engine.Result
}

func Build(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, network egress.Network, log *slog.Logger, version string) (*App, error) {
	return build(ctx, cfg, pool, network, restic{gate.New(engine.New(engine.Release()), gate.Release()), runner.Run}, log, version)
}

func build(ctx context.Context, cfg config.Config, pool *pgxpool.Pool, network egress.Network, programs restic, log *slog.Logger, version string) (*App, error) {
	if err := database.CheckRights(ctx, pool); err != nil {
		return nil, err
	}
	vault, err := sealing.New(cfg.SecretKey)
	if err != nil {
		return nil, err
	}
	if err := vault.Check(ctx, pool); err != nil {
		return nil, err
	}
	files, err := webapp.Files()
	if err != nil {
		return nil, err
	}
	rules := egress.Rules{Private: cfg.PrivateTargets, Internal: func() []string {
		return append(database.Endpoints(pool), cfg.HTTPAddr, cfg.MetricsAddr)
	}}
	outside := egress.NewClient(network, rules)
	accounts, err := buildAccounts(cfg, pool, vault, openid.New(outside), log)
	if err != nil {
		return nil, err
	}
	bell, client := worker.NewBell(), s3.New(outside)
	tests := probe.New(pool, vault, client, bell, log)
	kits := kit.New(pool, vault, programs.gate)
	backups := repositories.New(pool, vault, client, kits, programs.gate, func(ctx context.Context, job runner.Job) engine.Result {
		return programs.start(ctx, job, network, rules)
	}, bell, log)
	jobs := backups.Programs()
	maps.Copy(jobs, queue.Programs{queue.StorageTest: tests})
	works := worker.New(pool, jobs, bell, cfg.DataDir, log)
	reg := telemetry.NewRegistry(pool, version)
	options := router.Options{
		Log: log, Durations: telemetry.NewRequestDurations(reg), TrustedProxies: cfg.TrustedProxies, PublicURL: cfg.PublicURL.String(), Pool: pool,
	}
	api, err := router.New(httpapi.Routes(httpapi.Services{
		Ready: func(ctx context.Context) error {
			err := pool.Ping(ctx)
			if err != nil {
				log.WarnContext(ctx, "not ready", "cause", fault.Describe(err))
			}
			return err
		},
		Web: webapp.Handler(files), Pool: pool, Accounts: accounts, Organizations: tenancy.New(pool), Storages: storages.New(pool, vault, tests),
		Kits: kits, Repositories: backups,
		System: instance.System{Version: version, PublicURL: options.PublicURL, SecretKeySource: config.SecretKeySource},
	}), options)
	if err != nil {
		return nil, err
	}
	metrics, err := router.New(httpapi.MetricsRoutes(reg), options)
	if err != nil {
		return nil, err
	}
	sweep := func(ctx context.Context) error {
		return errors.Join(accounts.EndExpired(ctx), works.Sweep(ctx))
	}
	return &App{API: api, Metrics: metrics, cfg: cfg, log: log, version: version, drain: drainTimeout, sweep: sweep, pause: sweepPause, worker: works}, nil
}

func buildAccounts(cfg config.Config, pool *pgxpool.Pool, vault *sealing.Vault, client *openid.Client, log *slog.Logger) (*identity.Service, error) {
	keys, err := passkeys.New(pool, cfg.PublicURL, log)
	if err != nil {
		return nil, err
	}
	store := providers.New(pool, vault, client, cfg.PublicURL.String(), keys.Host(), log)
	return identity.New(pool, cfg.SetupSecret, client, store, twostep.New(pool, vault, cfg.PublicURL.Host, keys.Host()), keys, log), nil
}

func (a *App) Serve(ctx context.Context) error {
	if err := a.worker.Register(ctx); err != nil {
		return err
	}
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
	group.Go(func() error {
		a.keepSweeping(ctx)
		return nil
	})
	group.Go(func() error { return a.worker.Work(ctx) })
	return group.Wait()
}

func (a *App) keepSweeping(ctx context.Context) {
	for ctx.Err() == nil {
		if err := a.sweep(ctx); err != nil && ctx.Err() == nil {
			a.log.WarnContext(ctx, "what has expired is still there", "cause", fault.Describe(err))
		}
		select {
		case <-ctx.Done():
		case <-time.After(a.pause):
		}
	}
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
