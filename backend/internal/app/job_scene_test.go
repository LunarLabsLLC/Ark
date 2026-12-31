package app_test

import (
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/config"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/egress"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

const (
	storeAddress     = "TEST_STORE_ADDRESS"
	storeCertificate = "TEST_STORE_CERTIFICATE"
)

func TestMain(m *testing.M) {
	if address, apart := os.LookupEnv(storeAddress); apart {
		if err := serveApart(context.Background(), address, os.Getenv(storeCertificate)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

func serveApart(ctx context.Context, address, encoded string) error {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return err
	}
	certificate, err := x509.ParseCertificate(raw)
	if err != nil {
		return err
	}
	roots := x509.NewCertPool()
	roots.AddCert(certificate)
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return err
	}
	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	network := s3test.Joined(egress.Network{
		Lookup: func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("no such host") },
		Own:    func() ([]net.Addr, error) { return nil, nil },
		Roots:  roots,
	}, address)
	a, err := app.BuildWith(ctx, cfg, pool, network, withStandIn(), slog.New(slog.NewJSONHandler(os.Stdout, nil)), "1.2.3-test")
	if err != nil {
		return err
	}
	a.SweepEvery(time.Hour)
	return a.Serve(ctx)
}

func (s *scene) processOn(dataDir string) (kill func()) {
	s.t.Helper()
	program, err := os.Executable()
	if err != nil {
		s.t.Fatal(err)
	}
	address, certificate := s.store.Listens()
	set := environment(s.t, s.db.application.String())
	set["ARK_DATA_DIR"], set[storeAddress], set[storeCertificate] = dataDir, address, base64.StdEncoding.EncodeToString(certificate)
	command, logs, ended := exec.CommandContext(s.t.Context(), program), &syncBuffer{}, make(chan error)
	for name, value := range set {
		command.Env = append(command.Env, name+"="+value)
	}
	command.Stdout, command.Stderr = logs, os.Stderr
	if err := command.Start(); err != nil {
		s.t.Fatal(err)
	}
	go func() {
		defer close(ended)
		_ = command.Wait()
	}()
	kill = sync.OnceFunc(func() {
		_ = command.Process.Kill()
		for range ended {
			continue
		}
	})
	s.t.Cleanup(kill)
	listening(s.t, logs, ended)
	return kill
}

func (s *scene) another() *scene {
	s.t.Helper()
	return s.anotherOn(s.t.TempDir())
}

func (s *scene) anotherOn(dataDir string) *scene {
	s.t.Helper()
	return s.anotherWith(dataDir, connect(s.t, s.db.application.String()))
}

func (s *scene) anotherWith(dataDir string, pool *pgxpool.Pool) *scene {
	s.t.Helper()
	cfg := configure(s.t, s.db.application.String())
	cfg.DataDir = dataDir
	other := bare(s.t, launchOn(s.t, s.db, cfg, s.Network(), pool))
	other.outside, other.home, other.other = s.outside, s.home, s.other
	return other
}

func (p place) seenFrom(other *scene) place {
	owner := *p.owner
	owner.scene = other
	p.scene, p.owner = other, &owner
	return p
}

func (in *instance) sweeps() {
	in.t.Helper()
	if err := in.app.Sweep(in.t.Context()); err != nil {
		in.t.Fatal(err)
	}
}

func (in *instance) endLeases() {
	in.t.Helper()
	if _, err := in.owner.Exec(in.t.Context(), `UPDATE job_attempts SET lease_until = clock_timestamp() WHERE outcome IS NULL`); err != nil {
		in.t.Fatal(err)
	}
	in.sweeps()
}

func (p place) jobs(query string) []jobs.Job {
	p.t.Helper()
	all := read[struct{ Data []jobs.Job }](p.t, p.owner.must(http.MethodGet, "/api/v1/orgs/"+p.org.slug+"/jobs"+query, nil)).Data
	return slices.DeleteFunc(all, func(j jobs.Job) bool { return j.Target.ID == nil || *j.Target.ID != p.id })
}

func (p place) job() jobs.Job {
	p.t.Helper()
	all := p.jobs("")
	if len(all) == 0 {
		p.t.Fatal("the storage has no job")
	}
	return read[jobs.Job](p.t, p.owner.must(http.MethodGet, "/api/v1/orgs/"+p.org.slug+"/jobs/"+all[0].ID, nil))
}

func (p place) isOpen(jobID string) bool {
	p.t.Helper()
	return slices.ContainsFunc(p.jobs("?open=true"), func(j jobs.Job) bool { return j.ID == jobID })
}

func toldJob(t *testing.T, name string, got jobs.Job, state, outcome string, reserved bool) {
	t.Helper()
	found := "none"
	if got.Attempt != nil {
		found = "open"
		if got.Attempt.Outcome != nil {
			found = *got.Attempt.Outcome
		}
	}
	if finished := !slices.Contains([]string{"queued", "running", "unknown"}, state); got.State != state || found != outcome || got.PlaceReserved != reserved || (got.FinishedAt != nil) != finished {
		t.Errorf("%s: the job is %s with the attempt %s, reserved %v and finished %v, want %s, %s, %v and %v", name, got.State, found, got.PlaceReserved, got.FinishedAt, state, outcome, reserved, finished)
	}
}

func (s *scene) oldJob(p place) (id string) {
	s.t.Helper()
	return s.value(`
		WITH test AS (
			INSERT INTO storage_tests (organization_id, storage_id, reader_id, maintenance_id, address, object, state, started_by, started_at, ended_at, request_id)
			SELECT s.organization_id, s.id, r.id, m.id, s.address, 'old', 'passed', s.created_by, now() - interval '2 hours', now() - interval '2 hours', 'old'
			FROM storages s JOIN storage_credentials r ON r.storage_id = s.id AND r.identity = 'reader' JOIN storage_credentials m ON m.storage_id = s.id AND m.identity = 'maintenance'
			WHERE s.id = $1 RETURNING id, organization_id, storage_id, started_by
		), intent AS (
			INSERT INTO audit_events (organization_id, action, result, actor_type, actor_id, actor_name, target_type, target_id, target_name, request_id)
			SELECT organization_id, 'storage.test', 'intent', 'user', started_by, 'Somebody', 'storage', storage_id, 'Storage', 'old' FROM test RETURNING id
		)
		INSERT INTO jobs (organization_id, kind, state, priority, place, storage_test_id, intent_id, not_after, finished_at)
		SELECT organization_id, 'storage_test', 'succeeded', 10, 'old', test.id, intent.id, now(), now() FROM test, intent RETURNING id::text`, p.id)
}
