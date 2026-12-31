package app_test

import (
	"errors"
	"maps"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

const (
	permissionDenied = "42501"
	historyStays     = "23001"
	unknownParent    = "23503"
	checkFails       = "23514"
)

func refusedBy(t *testing.T, db database.Querier, code, statement string, args ...any) {
	t.Helper()
	_, err := db.Exec(t.Context(), statement, args...)
	if answer, ok := errors.AsType[*pgconn.PgError](err); !ok || answer.Code != code {
		t.Errorf("%s: %v, want the code %s", statement, err, code)
	}
}

func (s *scene) saves(o organization, change object) answer {
	s.t.Helper()
	body := s.newStorage(o)
	maps.Copy(body, change)
	return s.person(o, authz.RoleOwner).call(http.MethodPost, "/api/v1/orgs/"+o.slug+"/storages", body)
}

func (s *scene) check(o organization, change object) storages.Lookup {
	s.t.Helper()
	asked := object{"provider": s3test.Provider, "address": s3test.Address}
	maps.Copy(asked, change)
	query := url.Values{}
	for field, value := range asked {
		query.Set(field, value.(string))
	}
	return read[storages.Lookup](s.t, s.person(o, authz.RoleOwner).must(http.MethodGet, "/api/v1/orgs/"+o.slug+"/bucket-check?"+query.Encode(), nil))
}

func TestA6(t *testing.T) {
	t.Run("bucket-zero-requests", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		reserved, conflicting, stopped := unique("bucket"), s.bucket(s.home), s.register(s.home)
		s.operate("record-pbs-bucket", s3test.Provider, reserved)
		s.operate("record-pbs-bucket", s3test.Provider, conflicting)
		s.operate("record-pbs-bucket", s3test.Provider, stopped.bucket)
		s.operate("record-address", "https://s3-other.example.com", s3test.Provider+"-other")
		answers := map[string]bool{}
		for name, change := range map[string]object{
			"an unknown bucket":                {"bucket": "nobody-knows"},
			"a bucket of another organization": {"bucket": s.bucket(s.other)},
			"a bucket of PBS":                  {"bucket": reserved},
			"a bucket in conflict":             {"bucket": conflicting},
			"a storage in conflict":            {"bucket": stopped.bucket},
			"an unknown address":               {"address": "https://s3-unknown.example.com"},
			"an address of another provider":   {"address": "https://s3-other.example.com"},
			"an unknown provider":              {"provider": s3test.Provider + "-other"},
			"the alias of an access point":     {"bucket": "ark-1234567890-s3alias"},
			"the alias of an object lambda":    {"bucket": "ark-1234567890--ol-s3"},
		} {
			if _, given := change["bucket"]; !given {
				change["bucket"] = s.bucket(s.home)
			}
			s.savesNothing(name, func() {
				r := s.saves(s.home, change)
				refused(t, name, r, http.StatusConflict, "bucket_unusable")
				answers[refusal(t, r)] = true
				if found := s.check(s.home, change); found.Usable || found.UsedBy != nil {
					t.Errorf("%s: the check says %+v", name, found)
				}
			})
		}
		if len(answers) != 1 {
			t.Errorf("the answers tell the reasons apart: %v", answers)
		}
		s.unchanged("a test of a stopped storage", func() {
			refused(t, "a test of a stopped storage", stopped.order(), http.StatusConflict, "storage_stopped")
		})
		for _, given := range [][]string{{"ark-1234567890-s3alias"}, {"ark--x-s3"}, {"ark--table-s3"}} {
			if said, err := s.command("record-bucket", s3test.Provider, given[0], s.home.slug); err == nil {
				t.Errorf("the operator can record the alias %s: %s", given[0], said)
			}
		}
		if seen := s.store.Seen(); len(seen) > 0 {
			t.Errorf("the storage got %d requests, such as %s", len(seen), seen[0])
		}
	})

	t.Run("bucket-two-at-once", underEveryIsolation(func(t *testing.T, s *scene) {
		for range 5 {
			name := unique("bucket")
			errs := make([]error, 2)
			s.atOnce(2, func(i int) {
				_, errs[i] = s.command("record-bucket", s3test.Provider, name, []organization{s.home, s.other}[i].slug)
			})
			if (errs[0] == nil) == (errs[1] == nil) || s.value(`SELECT count(*)::text FROM bucket_owners WHERE bucket = $1`, name) != "1" {
				t.Errorf("two organizations record one bucket at once: %v", errs)
			}
			register := func(o organization) func() answer {
				owner, body := s.person(o, authz.RoleOwner), s.newStorage(o)
				body["bucket"] = name
				return func() answer { return owner.call(http.MethodPost, "/api/v1/orgs/"+o.slug+"/storages", body) }
			}
			got := s.together(register(s.home), register(s.home), register(s.other), register(s.other))
			if want := []int{http.StatusCreated, http.StatusConflict, http.StatusConflict, http.StatusConflict}; !slices.Equal(got, want) || s.value(`
				SELECT count(*)::text FROM storages s JOIN bucket_owners b ON b.id = s.bucket_owner_id WHERE b.bucket = $1`, name) != "1" {
				t.Errorf("one bucket registered four times at once: %v, want %v", got, want)
			}
		}
	}))

	t.Run("bucket-owner-change", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		for _, route := range s.app.API.Routes() {
			if route.Changes() && (strings.Contains(route.Path, "bucket") || strings.Contains(route.Path, "address") || strings.Contains(route.Action, "bucket")) {
				t.Errorf("%s may change an owner", route.Pattern())
			}
		}
		for _, body := range []object{{"bucket": "another"}, {"prefix": "another/"}, {"provider": "minio"}, {"organization_id": s.other.id}} {
			refused(t, "another owner through the storage", p.owner.call(http.MethodPatch, p.at, body), http.StatusBadRequest, "invalid_body")
		}
		for _, change := range []struct{ statement, value string }{
			{`UPDATE bucket_owners SET organization_id = $2 WHERE bucket = $1`, s.other.id},
			{`UPDATE bucket_owners SET organization_id = NULL, reserved_for = $2 WHERE bucket = $1`, "pbs"},
			{`UPDATE bucket_owners SET bucket = $2 WHERE bucket = $1`, "another"},
			{`UPDATE bucket_owners SET provider = $2 WHERE bucket = $1`, "minio-other"},
		} {
			refusedBy(t, s.pool, permissionDenied, change.statement, p.bucket, change.value)
			refusedBy(t, s.owner, historyStays, change.statement, p.bucket, change.value)
		}
		another := s.value(`SELECT id::text FROM bucket_owners WHERE bucket = $1`, s.bucket(s.home))
		for _, change := range []struct{ statement, value string }{
			{`UPDATE storages SET organization_id = $2 WHERE id = $1`, s.other.id},
			{`UPDATE storages SET bucket_owner_id = $2 WHERE id = $1`, another},
			{`UPDATE storages SET prefix = $2 WHERE id = $1`, "another/"},
		} {
			refusedBy(t, s.pool, permissionDenied, change.statement, p.id, change.value)
			refusedBy(t, s.owner, historyStays, change.statement, p.id, change.value)
		}
		for name, given := range map[string][]string{"record-bucket": {s3test.Provider, p.bucket, s.other.slug}, "forget-bucket": {s3test.Provider, p.bucket}} {
			if said, err := s.command(name, given...); err == nil {
				t.Errorf("%s takes a bucket away from its owner: %s", name, said)
			}
		}
		p.owner.must(http.MethodDelete, p.at, nil)
		if said, err := s.command("record-bucket", s3test.Provider, p.bucket, s.other.slug); err == nil {
			t.Errorf("the bucket of a removed storage gets another owner: %s", said)
		}
	})

	t.Run("bucket-conflict-stops", underEveryIsolation(func(t *testing.T, s *scene) {
		for _, after := range []int{1, 4, 9, wholeTest - 1} {
			for what, c := range map[string]struct {
				state string
				stop  func(p place)
			}{
				"a conflict": {"stopped", func(p place) { s.operate("record-pbs-bucket", s3test.Provider, p.bucket) }},
				"a removal":  {"removed", func(p place) { p.owner.must(http.MethodDelete, p.at, nil) }},
			} {
				name := what + " after " + strconv.Itoa(after) + " requests"
				p := s.register(s.organization())
				p.pausedAfter(after, func(pgx.Tx) { c.stop(p) })
				if seen := p.seen(); len(seen) != after {
					t.Errorf("%s: the storage got %d requests", name, len(seen))
				}
				now := p.now()
				told(t, name, now, c.state, "stopped", "credential_closed")
				p.expect(name, "maintenance untested", "reader untested")
				if got := p.outcomes(now.LastTest.ID); !slices.Equal(got, []string{"storage.test intent", "storage.test_result failed"}) {
					t.Errorf("%s: the events are %q", name, got)
				}
				for identity, id := range map[string]string{"reader": now.Reader.ID, "maintenance": now.Maintenance.ID} {
					if opened := s.opens(id, p.org.id); opened {
						t.Errorf("%s: the credential of %s can be opened", name, identity)
					}
				}
			}
		}

		p := s.register(s.organization())
		reached, release := s.store.Hold(t, 3)
		p.unattended = true
		p.order()
		p.unattended = false
		await(t, reached)
		stopped := make(chan error, 1)
		go func() {
			_, err := s.command("record-pbs-bucket", s3test.Provider, p.bucket)
			stopped <- err
		}()
		s.waits("the conflict to wait for the request", `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE '%FOR UPDATE OF b%')`)
		release()
		if err := <-stopped; err != nil {
			t.Error(err)
		}
		stored := len(p.seen())
		s.tested()
		s.store.Before(nil)
		if seen := p.seen(); len(seen) != stored {
			t.Errorf("a conflict during the third request: %d requests followed the stored conflict", len(seen)-stored)
		}
		told(t, "a conflict during a request", p.now(), "stopped", "stopped", "credential_closed")
		s.operate("clear-conflict", s3test.Provider, p.bucket)
		told(t, "after the conflict", p.test(), "tested", "passed", "")
	}))

	t.Run("credential-ends-while-waiting", underEveryIsolation(func(t *testing.T, s *scene) {
		const shortly = 3 * time.Second
		p := s.register(s.home)
		if _, err := s.owner.Exec(t.Context(), `UPDATE storage_credentials SET expires_at = clock_timestamp() + $2::interval WHERE storage_id = $1`, p.id, shortly); err != nil {
			t.Fatal(err)
		}
		tx, err := s.owner.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(t.Context()) }()
		if _, err := tx.Exec(t.Context(), `SELECT 1 FROM bucket_owners WHERE bucket = $1 FOR UPDATE`, p.bucket); err != nil {
			t.Fatal(err)
		}
		p.unattended = true
		if r := p.order(); r.StatusCode != http.StatusAccepted {
			t.Fatalf("order = %d %s", r.StatusCode, r.body)
		}
		s.waitsFor(tx)
		if _, err := tx.Exec(t.Context(), `SELECT pg_sleep($1)`, shortly.Seconds()); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		s.tested()
		told(t, "a credential that ended while it waited", p.now(), "not_tested", "stopped", "credential_closed")
		if seen := s.store.Seen(); len(seen) != 0 {
			t.Errorf("the storage got %d requests", len(seen))
		}
		refused(t, "a test with an ended credential", p.order(), http.StatusConflict, "credential_ended")
	}))

	t.Run("operator-record-as-application", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		s.operate("record-address", "https://s3-other.example.com", s3test.Provider+"-other")
		s.operate("record-pbs-bucket", s3test.Provider, p.bucket)
		spare := s.bucket(s.home)
		s.unchanged("the records of the operator", func() {
			for _, statement := range []string{
				`INSERT INTO provider_addresses (address, provider) VALUES ('https://s3-unknown.example.com', 'minio')`,
				`UPDATE provider_addresses SET provider = 'minio'`, `DELETE FROM provider_addresses`, `TRUNCATE provider_addresses CASCADE`,
				`INSERT INTO bucket_owners (provider, bucket, organization_id) SELECT 'minio', 'mine', id FROM organizations LIMIT 1`,
				`UPDATE bucket_owners SET conflict_since = NULL`, `UPDATE bucket_owners SET recorded_at = now()`, `DELETE FROM bucket_owners`, `TRUNCATE bucket_owners CASCADE`,
				`INSERT INTO pbs_statement DEFAULT VALUES`, `UPDATE pbs_statement SET stated_at = now()`, `DELETE FROM pbs_statement`,
				`ALTER TABLE bucket_owners DISABLE TRIGGER ALL`, `SELECT 1 FROM bucket_owners FOR UPDATE`, `DELETE FROM storages`, `DELETE FROM storage_credentials`, `DELETE FROM storage_tests`,
			} {
				refusedBy(t, s.pool, permissionDenied, statement)
			}
			for _, address := range []string{"https://s3-unknown.example.com", "https://s3-other.example.com"} {
				refusedBy(t, s.pool, unknownParent, `UPDATE storages SET address = $2 WHERE id = $1`, p.id, address)
				refusedBy(t, s.pool, unknownParent, `
					INSERT INTO storages (organization_id, name, address, provider, bucket_owner_id, created_by) SELECT organization_id, 'Another', $2, provider, id, $3
					FROM bucket_owners WHERE bucket = $1`, spare, address, p.owner.userID)
			}
		})
		q := s.register(s.home)
		for _, address := range []string{"https://s3-unknown.example.com", "https://s3-other.example.com"} {
			s.unchanged(address, func() {
				refused(t, address, q.owner.call(http.MethodPatch, q.at, object{"address": address}), http.StatusConflict, "bucket_unusable")
			})
		}
		if seen := s.store.Seen(); len(seen) > 0 {
			t.Errorf("the storage got %d requests", len(seen))
		}
	})

	t.Run("bucket-without-pbs-answer", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		if _, err := s.owner.Exec(t.Context(), `DELETE FROM pbs_statement`); err != nil {
			t.Fatal(err)
		}
		name := s.bucket(s.home)
		s.savesNothing("a storage without the statement", func() {
			refused(t, "a storage without the statement", s.saves(s.home, object{"bucket": name}), http.StatusConflict, "bucket_unusable")
			if found := s.check(s.home, object{"bucket": name}); found.Usable {
				t.Error("the check says that the bucket can be used")
			}
		})
		if said, err := s.command("show-records"); err != nil || !strings.Contains(said, "not stated") {
			t.Errorf("show-records says %q %v", said, err)
		}
		s.operate("record-pbs-bucket", s3test.Provider, unique("bucket"))
		if r := s.saves(s.home, object{"bucket": name}); r.StatusCode != http.StatusCreated {
			t.Errorf("a storage after the statement = %d %s", r.StatusCode, r.body)
		}
		if said, err := s.command("record-no-pbs-buckets"); err == nil {
			t.Errorf("the operator can state that no PBS uses a bucket beside one that is reserved for it: %s", said)
		}
	})

	t.Run("operator-conflict-while-serving", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		program := filepath.Join(t.TempDir(), "ark-server")
		if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", program, "../../cmd/ark-server").CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		command := func(url string, given ...string) (string, error) {
			cmd := exec.CommandContext(t.Context(), program, given...)
			cmd.Env = []string{"ARK_MIGRATION_DATABASE_URL_FILE=" + secretFile(t, url)}
			out, err := cmd.CombinedOutput()
			return string(out), err
		}
		p := s.register(s.home)
		if out, err := command(s.db.application.String(), "record-pbs-bucket", s3test.Provider, p.bucket); err == nil {
			t.Errorf("the application user records a conflict: %s", out)
		}
		const after = 5
		p.pausedAfter(after, func(pgx.Tx) {
			get(t, s.api+"/healthz")
			out, err := command(s.db.owner.String(), "record-pbs-bucket", s3test.Provider, p.bucket)
			if err != nil || !strings.Contains(out, "is now in conflict") {
				t.Errorf("the operator command: %v %s", err, out)
			}
			password, _ := s.db.owner.User.Password()
			marks{"password of the operator": password}.search(t, "the output of the command", out)
			if r := get(t, s.api+"/readyz"); r.StatusCode != http.StatusOK {
				t.Errorf("the server beside the command = %d %s", r.StatusCode, r.body)
			}
		})
		if seen := p.seen(); len(seen) != after {
			t.Errorf("the storage got %d requests, want %d", len(seen), after)
		}
		told(t, "a conflict while the server serves", p.now(), "stopped", "stopped", "credential_closed")
		if user := s.value(`SELECT current_user::text || ' ' || pg_has_role(current_user, $1, 'MEMBER')`, s.db.owner.User.Username()); user != s.db.application.User.Username()+" false" {
			t.Errorf("the server signs in as %s", user)
		}
		var event struct{ actor, name, result, id string }
		if err := s.owner.QueryRow(t.Context(), `
			SELECT actor_type, target_name, result, coalesce(actor_id::text, '') FROM audit_events WHERE action = 'bucket.stop' AND organization_id = $1`, s.home.id).
			Scan(&event.actor, &event.name, &event.result, &event.id); err != nil {
			t.Fatal(err)
		}
		if event.actor != "operator" || event.name != s3test.Provider+"/"+p.bucket || event.result != "done" || event.id != "" {
			t.Errorf("the event of the operator is %+v", event)
		}
	})
}

func (s *scene) opens(credentialID, orgID string) (opened bool) {
	s.t.Helper()
	if err := pgx.BeginFunc(s.t.Context(), s.pool, func(tx pgx.Tx) error {
		var sealed []byte
		err := tx.QueryRow(s.t.Context(), `SELECT public.open_credential($1, $2)`, credentialID, orgID).Scan(&sealed)
		opened = sealed != nil
		return err
	}); err != nil {
		s.t.Fatal(err)
	}
	return opened
}
