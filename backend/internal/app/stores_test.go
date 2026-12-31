package app_test

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/operator"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

const (
	bucketCheck  = "GET /api/v1/orgs/{org}/bucket-check"
	ownPrefix    = "backups/"
	wholeTest    = 15
	firstRefusal = 10
)

func (in *instance) command(name string, given ...string) (said string, err error) {
	in.t.Helper()
	return operator.Commands[name].Run(in.t.Context(), in.owner, given)
}

func (in *instance) operate(name string, given ...string) {
	in.t.Helper()
	if _, err := in.command(name, given...); err != nil {
		in.t.Fatalf("%s %q: %v", name, given, err)
	}
}

func (s *scene) bucket(o organization) string {
	s.t.Helper()
	name := unique("bucket")
	s.operate("record-bucket", s3test.Provider, name, o.id)
	return name
}

func keyOf(key s3test.Key) object {
	typed := object{"access_key_id": key.ID, "secret_access_key": key.Secret, "session_token": key.Token, "expires_at": nil}
	if key.Token == "" {
		typed["session_token"] = nil
	}
	return typed
}

func (s *scene) newStorage(o organization) object {
	s.t.Helper()
	return object{
		"name": unique("Storage"), "provider": s3test.Provider, "address": s3test.Address, "bucket": s.bucket(o), "prefix": ownPrefix, "region": "us-east-1", "addressing": "path",
		"reader": keyOf(s.store.NewKey("reader", s3test.Reader)), "maintenance": keyOf(s.store.NewKey("maintenance", s3test.Maintenance)), "bypass_denied": true,
	}
}

type place struct {
	*scene
	org                 organization
	owner               *browser
	id, at, bucket      string
	reader, maintenance s3test.Key
}

func (s *scene) register(o organization) place {
	s.t.Helper()
	return s.registerWith(o, s3test.Reader, s3test.Maintenance)
}

func (s *scene) registerWith(o organization, reader, maintenance s3test.Rights) place {
	s.t.Helper()
	p := place{scene: s, org: o, owner: s.person(o, authz.RoleOwner), reader: s.store.NewKey("reader", reader), maintenance: s.store.NewKey("maintenance", maintenance)}
	body := s.newStorage(o)
	body["reader"], body["maintenance"], p.bucket = keyOf(p.reader), keyOf(p.maintenance), body["bucket"].(string)
	p.id = read[storages.Storage](s.t, p.owner.must(http.MethodPost, "/api/v1/orgs/"+o.slug+"/storages", body)).ID
	p.at = "/api/v1/orgs/" + o.slug + "/storages/" + p.id
	return p
}

func (p place) order() answer {
	p.t.Helper()
	return p.owner.call(http.MethodPost, p.at+"/tests", nil)
}

func (p place) test() storages.Storage {
	p.t.Helper()
	if r := p.order(); r.StatusCode != http.StatusAccepted {
		p.t.Fatalf("order a test = %d %s", r.StatusCode, r.body)
	}
	p.tested()
	return p.now()
}

func (p place) now() storages.Storage {
	p.t.Helper()
	return read[storages.Storage](p.t, p.owner.must(http.MethodGet, p.at, nil))
}

func (in *instance) tested() {
	in.t.Helper()
	in.waits("the ordered work to end", `SELECT NOT EXISTS (SELECT 1 FROM storage_tests WHERE state = 'running') AND NOT EXISTS (SELECT 1 FROM repositories WHERE state = 'creating')
		AND NOT EXISTS (SELECT 1 FROM jobs WHERE kind = 'check_key_files' AND state IN ('queued', 'running'))`)
}

const longestWait = 45 * time.Second

func (in *instance) waits(what, condition string, args ...any) {
	in.t.Helper()
	for deadline := time.Now().Add(longestWait); ; time.Sleep(5 * time.Millisecond) {
		var so bool
		if err := in.owner.QueryRow(in.t.Context(), condition, args...).Scan(&so); err != nil {
			in.t.Fatal(err)
		}
		if so {
			return
		}
		if time.Now().After(deadline) {
			in.t.Fatalf("waited too long for %s", what)
		}
	}
}

func await[T any](t *testing.T, from <-chan T) (got T) {
	t.Helper()
	select {
	case got = <-from:
	case <-time.After(longestWait):
		t.Fatal("waited too long for the server to get here")
	}
	return got
}

func (in *instance) locks(statement string, args ...any) pgx.Tx {
	in.t.Helper()
	tx, err := in.owner.Begin(in.t.Context())
	if err != nil {
		in.t.Fatal(err)
	}
	in.t.Cleanup(func() { _ = tx.Rollback(background()) })
	if _, err := tx.Exec(in.t.Context(), statement, args...); err != nil {
		in.t.Fatal(err)
	}
	return tx
}

func (in *instance) waitsFor(tx pgx.Tx) {
	in.t.Helper()
	in.waits("the server to wait for a lock", `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted AND $1 = ANY (pg_blocking_pids(pid)))`, tx.Conn().PgConn().PID())
}

func (in *instance) savesNothing(name string, act func()) {
	in.t.Helper()
	tables := []string{"storages", "storage_credentials", "storage_tests"}
	before := in.state(in.owner, tables...)
	act()
	if after := in.state(in.owner, tables...); after != before {
		in.t.Errorf("%s changed the storages:\n%s", name, difference(before, after))
	}
}

func (p place) seen() (seen []s3test.Request) {
	for _, request := range p.store.Seen() {
		if request.Key == p.reader.ID || request.Key == p.maintenance.ID {
			seen = append(seen, request)
		}
	}
	return seen
}

func (p place) pausedAfter(number int, meanwhile func(tx pgx.Tx)) {
	p.t.Helper()
	tx, err := p.scene.owner.Begin(p.t.Context())
	if err != nil {
		p.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(p.t.Context()) }()
	const lock = `UPDATE storage_tests SET request_id = request_id WHERE storage_id = $1 AND state = 'running'`
	reached := make(chan error, 1)
	p.unattended = true
	defer func() { p.unattended = false }()
	p.store.At(number, func() http.HandlerFunc {
		_, err := tx.Exec(p.t.Context(), lock, p.id)
		reached <- err
		return nil
	})
	if r := p.order(); r.StatusCode != http.StatusAccepted {
		p.t.Fatalf("order a test = %d %s", r.StatusCode, r.body)
	}
	if err := await(p.t, reached); err != nil {
		p.t.Fatal(err)
	}
	p.waitsFor(tx)
	meanwhile(tx)
	if err := tx.Commit(p.t.Context()); err != nil {
		p.t.Fatal(err)
	}
	p.tested()
	p.store.Before(nil)
}

func told(t *testing.T, name string, got storages.Storage, state, testState, problem string) {
	t.Helper()
	found := ""
	if got.LastTest == nil {
		t.Errorf("%s: there is no test", name)
		return
	}
	if got.LastTest.Problem != nil {
		found = *got.LastTest.Problem
	}
	if got.State != state || got.LastTest.State != testState || found != problem || (got.LastTest.EndedAt == nil) != (testState == "running") {
		t.Errorf("%s: the storage is %s and its test %s %q after %s, want %s and %s %q", name, got.State, got.LastTest.State, found, steps(*got.LastTest), state, testState, problem)
	}
}

func left(storage storages.Storage) (all []string) {
	for _, one := range storage.LastTest.Left {
		known := " unknown"
		if one.ID != nil {
			known = " named"
		}
		all = append(all, one.Kind+known)
	}
	return all
}

func steps(test probe.Test) (all string) {
	for _, step := range test.Steps {
		outcome := "cut off"
		if step.Outcome != nil {
			outcome = *step.Outcome
		}
		all += step.Name + " " + outcome + ", "
	}
	return all
}

func (p place) credentialStates() []string {
	p.t.Helper()
	var states []string
	if err := p.pool.QueryRow(p.t.Context(), `SELECT array_agg(identity || ' ' || state ORDER BY identity, created_at) FROM storage_credentials WHERE storage_id = $1`, p.id).Scan(&states); err != nil {
		p.t.Fatal(err)
	}
	return states
}

func (p place) expect(name string, states ...string) {
	p.t.Helper()
	if got := p.credentialStates(); !slices.Equal(got, states) {
		p.t.Errorf("%s: the credentials are %q, want %q", name, got, states)
	}
}

func (p place) outcomes(testID string) (results []string) {
	p.t.Helper()
	rows, err := p.pool.Query(p.t.Context(), `SELECT action || ' ' || result || coalesce(' ' || reason, '') FROM audit_events WHERE details ->> 'test' = $1 ORDER BY created_at, id`, testID)
	if err != nil {
		p.t.Fatal(err)
	}
	results, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		p.t.Fatal(err)
	}
	return results
}
