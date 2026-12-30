package app_test

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/database/databasetest"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/sealing"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/credential"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

func (p place) sends() {
	p.t.Helper()
	p.unattended = true
	defer func() { p.unattended = false }()
	if r := p.order(); r.StatusCode != http.StatusAccepted {
		p.t.Fatalf("order a test = %d %s", r.StatusCode, r.body)
	}
}

func TestA1Storages(t *testing.T) {
	t.Run("authz-revoked-before-task", underEveryIsolation(func(t *testing.T, s *scene) {
		for name, c := range map[string]struct {
			revoke         func(p place)
			reason, result string
		}{
			"nothing": {func(place) {}, "", "passed"},
			"another role": {func(p place) {
				p.run(`UPDATE memberships SET role_id = $2 WHERE user_id = $1`, p.owner.userID, p.roleID("operator"))
			}, "permission_denied", "stopped"},
			"the end of the membership": {func(p place) { p.run(`DELETE FROM memberships WHERE user_id = $1`, p.owner.userID) }, "not_found", "stopped"},
			"a requirement they do not meet": {func(p place) {
				p.run(`UPDATE organizations SET two_step_required = true WHERE id = $1`, p.org.id)
			}, "two_step_required", "stopped"},
			"the end of the session": {func(p place) { p.run(`DELETE FROM sessions WHERE user_id = $1`, p.owner.userID) }, "unauthenticated", "stopped"},
		} {
			var held []place
			for range probe.AtOnce {
				held = append(held, s.register(s.organization()))
			}
			waiting := s.register(s.home)
			free := make(chan struct{})
			reached := make(chan struct{}, wholeTest*len(held))
			s.store.Before(func(request s3test.Request) http.HandlerFunc {
				if slices.ContainsFunc(held, func(p place) bool { return p.maintenance.ID == request.Key }) {
					reached <- struct{}{}
					<-free
				}
				return nil
			})
			for _, p := range held {
				p.sends()
				<-reached
			}
			waiting.sends()
			c.revoke(waiting)
			close(free)
			s.tested()
			s.store.Before(nil)
			s.run(`UPDATE organizations SET two_step_required = false`)
			for _, p := range held {
				told(t, name+": a test before it", p.now(), "tested", "passed", "")
			}
			var state, id string
			var problem *string
			if err := s.pool.QueryRow(t.Context(), `SELECT state, id::text, problem FROM storage_tests WHERE storage_id = $1`, waiting.id).Scan(&state, &id, &problem); err != nil {
				t.Fatal(err)
			}
			seen, want := len(waiting.seen()), []string{"storage.test intent", "storage.test_result done"}
			if c.reason != "" {
				want[1] = "storage.test_result refused " + c.reason
				waiting.expect(name, "maintenance untested", "reader untested")
				if problem == nil || *problem != "right_ended" {
					t.Errorf("after %s: the problem of the test is %v", name, problem)
				}
			}
			if state != c.result || (seen == 0) != (c.reason != "") {
				t.Errorf("after %s: the test is %s with %d requests", name, state, seen)
			}
			if got := waiting.outcomes(id); !slices.Equal(got, want) {
				t.Errorf("after %s: the events are %q, want %q", name, got, want)
			}
		}
	}))
}

func TestA4Storages(t *testing.T) {
	t.Run("audit-crash-after-intent", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		const during = 6
		reached, release := s.store.Hold(t, during)
		p.sends()
		<-reached
		if now := p.now(); now.State != "testing" || now.LastTest.State != "running" {
			t.Errorf("during a test the storage is %s and the test %s", now.State, now.LastTest.State)
		}

		after := bare(t, launch(t, s.db, configure(t, s.db.application.String()), s.Network()))
		after.outside = s.outside
		q, owner := p, *p.owner
		owner.scene, q.scene, q.owner = after, after, &owner
		got := q.now()
		told(t, "after the restart", got, "test_unknown", "unknown", "")
		q.expect("after the restart", "maintenance untested", "reader untested")
		want := []string{"storage.test intent", "storage.test_result unknown"}
		if events := q.outcomes(got.LastTest.ID); !slices.Equal(events, want) {
			t.Errorf("after the restart the events are %q, want %q", events, want)
		}
		type event struct {
			actor, name, request, address, state string
		}
		var told event
		if err := s.pool.QueryRow(t.Context(), `
			SELECT e.actor_type, e.target_name, e.request_id, host(e.ip), e.details ->> 'state' FROM audit_events e WHERE e.action = 'storage.test_result' AND e.target_id = $1`, p.id).
			Scan(&told.actor, &told.name, &told.request, &told.address, &told.state); err != nil {
			t.Fatal(err)
		}
		if want := (event{"unknown", got.Name, s.value(`SELECT request_id FROM audit_events WHERE action = 'storage.test' AND target_id = $1`, p.id), p.owner.address, "unknown"}); told != want {
			t.Errorf("the event is %+v, want %+v", told, want)
		}
		for range 2 {
			if err := after.app.Sweep(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		release()
		s.store.Before(nil)
		s.stop()
		if seen := p.seen(); len(seen) != during {
			t.Errorf("the storage got %d requests, want %d", len(seen), during)
		}
		if events := q.outcomes(got.LastTest.ID); !slices.Equal(events, want) {
			t.Errorf("after the end of the first server the events are %q, want %q", events, want)
		}
		if ids := s.value(`SELECT count(*)::text FROM storage_tests`); ids != "1" {
			t.Errorf("there are %s tests, so something repeats them", ids)
		}
		next := q.test()
		if told := next.LastTest; next.State != "tested" || told.Object == got.LastTest.Object {
			t.Errorf("the next test is %s and writes %s", next.State, told.Object)
		}
	})

	t.Run("a test that hangs", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		const during = 6
		reached, release := s.store.Hold(t, during)
		p.sends()
		<-reached
		if err := s.app.Sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
		if state := p.now().State; state != "testing" {
			t.Errorf("a running test is %s after a minute", state)
		}
		if _, err := s.owner.Exec(t.Context(), `UPDATE storage_tests SET started_at = started_at - $1::interval`, probe.LostAfter); err != nil {
			t.Fatal(err)
		}
		if err := s.app.Sweep(t.Context()); err != nil {
			t.Fatal(err)
		}
		got := p.now()
		told(t, "after half an hour", got, "test_unknown", "unknown", "")
		if left, want := left(got), []string{"version named", "unfinished_upload named"}; !slices.Equal(left, want) {
			t.Errorf("after half an hour what is left is %q, want %q", left, want)
		}
		release()
		for deadline := time.Now().Add(10 * time.Second); !strings.Contains(s.logs.String(), "a storage test was cut off") && time.Now().Before(deadline); {
			time.Sleep(5 * time.Millisecond)
		}
		if seen := p.seen(); len(seen) != during {
			t.Errorf("a test that has ended goes on: the storage got %d requests, want %d", len(seen), during)
		}
		if events, want := p.outcomes(got.LastTest.ID), []string{"storage.test intent", "storage.test_result unknown"}; !slices.Equal(events, want) {
			t.Errorf("after the answer the events are %q, want %q", events, want)
		}
		if after := p.now(); !reflect.DeepEqual(after.LastTest, got.LastTest) {
			t.Errorf("the late answer changes the test from %+v to %+v", got.LastTest, after.LastTest)
		}
	})
}

func TestA5Storages(t *testing.T) {
	const unknown = "marked-secret-that-only-the-storage-knows"
	t.Run("secret-unknown-in-answer", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		c := newCollection()
		c.add("secret of the storage", unknown)
		s.watch = c.watch
		headers := func(w http.ResponseWriter) {
			for _, name := range []string{"Location", "X-Amz-Request-Id", "X-Amz-Id-2", "X-Amz-Bucket-Region", "Server", "Set-Cookie", "Www-Authenticate", unknown} {
				w.Header().Set(name, unknown)
			}
		}
		failing := func(status int, code string) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				headers(w)
				s3test.Fail(status, code, unknown+"</Message><Key>"+unknown+"</Key><Message>")(w, r)
			}
		}
		tried := 0
		for name, answer := range map[string]http.HandlerFunc{
			"a refusal":           failing(http.StatusForbidden, "AccessDenied"),
			"a refusal by secret": failing(http.StatusForbidden, unknown),
			"a bad request":       failing(http.StatusBadRequest, "InvalidRequest"),
			"an error":            failing(http.StatusInternalServerError, unknown),
			"a redirect":          failing(http.StatusMovedPermanently, "PermanentRedirect"),
			"a success": func(w http.ResponseWriter, _ *http.Request) {
				headers(w)
				w.Header().Set("Etag", `"`+unknown+`"`)
				_, _ = fmt.Fprintf(w, "<%s><Mode>%s</Mode><Status>%s</Status></%s>", "Retention", unknown, unknown, "Retention")
			},
			"no document": func(w http.ResponseWriter, _ *http.Request) {
				headers(w)
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(unknown))
			},
			"a header that is too long": func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-Long", strings.Repeat(unknown, 2000))
			},
		} {
			for number := range wholeTest {
				p := s.register(s.organization())
				s.store.At(number+1, func() http.HandlerFunc { return answer })
				got := p.test()
				s.store.Before(nil)
				if len(p.seen()) <= number {
					t.Fatalf("%s at request %d: the test is %s after %d requests", name, number+1, got.LastTest.State, len(p.seen()))
				}
				tried++
				p.owner.must(http.MethodGet, "/api/v1/orgs/"+p.org.slug+"/audit-events", nil)
				p.owner.must(http.MethodGet, p.at+"/tests", nil)
			}
		}
		s.operator.must(http.MethodGet, "/api/v1/admin/audit-events", nil)
		metrics := get(t, s.metrics+"/metrics").body
		s.stop()
		c.secrets.searchLog(t, s.logs)
		c.secrets.search(t, "the metrics", metrics)
		c.store(s)
		c.store(s, "audit_events")
		c.check(t)
		if said := strings.Count(s.logs.String(), "a storage did not do what its test asked"); tried != 8*wholeTest || said < tried/2 {
			t.Errorf("%d answers were tried, and the log has %d of them", tried, said)
		}
	})

	t.Run("credential-as-application", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		now := p.now()
		vault, err := sealing.New(configure(t, s.db.application.String()).SecretKey)
		if err != nil {
			t.Fatal(err)
		}
		open := func(id string) (key s3.Key, opened bool) {
			t.Helper()
			if err := pgx.BeginFunc(t.Context(), s.pool, func(tx pgx.Tx) (err error) {
				key, opened, err = credential.Open(t.Context(), tx, vault, s.home.id, id)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			return key, opened
		}
		for id, want := range map[string]s3test.Key{now.Reader.ID: p.reader, now.Maintenance.ID: p.maintenance} {
			if key, opened := open(id); !opened || key.AccessKeyID.Reveal() != want.ID || key.SecretAccessKey.Reveal() != want.Secret || key.SessionToken.Reveal() != want.Token {
				t.Errorf("the application opens another credential for %s: %v", want.ID, opened)
			}
		}
		s.unchanged("the sealed column", func() {
			for _, statement := range []string{
				`SELECT sealed_secret FROM storage_credentials`, `SELECT * FROM storage_credentials`, `SELECT to_jsonb(c) FROM storage_credentials c`,
				`SELECT 1 FROM storage_credentials WHERE sealed_secret IS NOT NULL`, `SELECT 1 FROM storage_credentials ORDER BY sealed_secret`,
				`UPDATE storage_credentials SET sealed_secret = '\x00'`, `UPDATE storage_credentials SET expires_at = NULL`, `UPDATE storage_credentials SET storage_id = id`,
				`UPDATE storage_credentials SET state = 'untested' RETURNING sealed_secret`, `CREATE OR REPLACE FUNCTION public.open_credential(uuid, uuid) RETURNS bytea RETURN NULL`,
				`ALTER FUNCTION public.open_credential(uuid, uuid) SECURITY INVOKER`, `DROP FUNCTION public.open_credential(uuid, uuid)`,
				`SET ROLE ` + pgx.Identifier{s.value(`SELECT proowner::regrole::text FROM pg_proc WHERE proname = 'open_credential'`)}.Sanitize(),
			} {
				refusedBy(t, s.pool, permissionDenied, statement)
			}
		})

		_, another := databasetest.URLs(t)
		another.Path = s.db.application.Path
		refusedBy(t, connect(t, another.String()), permissionDenied, `SELECT public.open_credential($1, $2)`, now.Reader.ID, s.home.id)

		s.operate("record-pbs-bucket", s3test.Provider, p.bucket)
		if _, err := s.owner.Exec(t.Context(), `DO $$ BEGIN EXECUTE format('GRANT TEMPORARY ON DATABASE %I TO PUBLIC', current_database()); END $$`); err != nil {
			t.Fatal(err)
		}
		if err := pgx.BeginFunc(t.Context(), s.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), `
				CREATE TEMPORARY TABLE bucket_owners AS SELECT id, organization_id, provider, bucket, reserved_for, recorded_at, NULL::timestamptz AS conflict_since FROM public.bucket_owners;
				CREATE TEMPORARY TABLE storages AS SELECT * FROM public.storages;
				CREATE TEMPORARY TABLE storage_credentials AS SELECT id, organization_id, storage_id, state, expires_at, '\x01'::bytea AS sealed_secret FROM public.storage_credentials;
				SET LOCAL search_path = pg_temp, public`); err != nil {
				return err
			}
			var sealed []byte
			if err := tx.QueryRow(t.Context(), `SELECT public.open_credential($1, $2)`, now.Reader.ID, s.home.id).Scan(&sealed); err != nil {
				return err
			}
			if sealed != nil {
				t.Errorf("a table of the same name opens %x", sealed)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		if _, opened := open(now.Reader.ID); opened {
			t.Error("the credential of a bucket in conflict opens")
		}
		s.operate("clear-conflict", s3test.Provider, p.bucket)
		if _, opened := open(now.Reader.ID); !opened {
			t.Error("the credential does not open after the conflict")
		}
		for name, change := range map[string]string{
			"a failed credential": `UPDATE storage_credentials SET state = 'failed' WHERE id = $1`,
			"a former credential": `UPDATE storage_credentials SET state = 'previous', tested_at = now(), can_write = false, can_delete = false, can_delete_versions = false WHERE id = $1`,
			"an ended credential": `UPDATE storage_credentials SET state = 'untested', expires_at = now() - interval '1 second' WHERE id = $1`,
			"a removed storage":   `UPDATE storages SET removed_at = now() WHERE id = (SELECT storage_id FROM storage_credentials WHERE id = $1)`,
		} {
			tx, err := s.owner.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			var sealed []byte
			if _, err := tx.Exec(t.Context(), change, now.Reader.ID); err != nil {
				t.Fatal(err)
			}
			if err := tx.QueryRow(t.Context(), `SELECT public.open_credential($1, $2)`, now.Reader.ID, s.home.id).Scan(&sealed); err != nil || sealed != nil {
				t.Errorf("%s opens: %v", name, err)
			}
			if err := tx.Rollback(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
	})
}

func TestStorages(t *testing.T) {
	t.Run("abilities", func(t *testing.T) {
		t.Parallel()
		say := func(value *bool) string {
			if value == nil {
				return "unknown"
			}
			return strconv.FormatBool(*value)
		}
		for name, c := range map[string]struct {
			kind s3test.Kind
			want string
		}{
			"plain":             {s3test.Kind{}, "true true false unknown"},
			"a lifecycle rule":  {s3test.Kind{Expires: true}, "true true false true"},
			"without multipart": {s3test.Kind{WithoutMultipart: true}, "true false false unknown"},
		} {
			s := populate(t)
			s.store.Become(c.kind)
			now := s.register(s.home).test()
			told(t, name, now, "tested", "passed", "")
			if a := now.Abilities; now.TestedAt == nil || strings.Join([]string{say(a.Versioning), say(a.Multipart), say(a.ObjectLock), say(a.Expiration)}, " ") != c.want {
				t.Errorf("%s: the abilities are %s %s %s %s, want %s", name, say(a.Versioning), say(a.Multipart), say(a.ObjectLock), say(a.Expiration), c.want)
			}
		}
	})

	t.Run("a new credential", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		p.test()
		p.expect("after the first test", "maintenance current", "reader current")
		replace := func(rights s3test.Rights) {
			t.Helper()
			p.reader = s.store.NewKey("reader", rights)
			p.owner.must(http.MethodPost, p.at+"/credentials", object{"identity": "reader", "key": keyOf(p.reader), "bypass_denied": true})
		}
		first := p.now().Reader.ID
		replace(s3test.Rights{Writes: true})
		p.expect("before the test of another", "maintenance current", "reader current", "reader untested")
		if now := p.now(); now.Reader.ID != first || now.State != "tested" {
			t.Errorf("before the test the storage is %s with the reader %s", now.State, now.Reader.ID)
		}
		told(t, "a reader that can write", p.test(), "test_failed", "failed", "reader_can_write")
		p.expect("after its failure", "maintenance current", "reader current", "reader failed")
		told(t, "the one in force", p.test(), "tested", "passed", "")
		replace(s3test.Reader)
		told(t, "a good one", p.test(), "tested", "passed", "")
		p.expect("after it passed", "maintenance current", "reader previous", "reader failed", "reader current")
		replace(s3test.Reader)
		replace(s3test.Reader)
		p.expect("two before a test", "maintenance current", "reader previous", "reader failed", "reader current", "reader failed", "reader untested")
		listed := read[struct{ Data []credential.Credential }](t, p.owner.must(http.MethodGet, p.at+"/credentials", nil)).Data
		if len(listed) != 6 || listed[0].State != "untested" || listed[0].CreatedBy != p.owner.name || listed[1].State != "failed" || listed[1].TestedAt != nil {
			t.Errorf("the list has %+v", listed)
		}
		s.unchanged("without the statement", func() {
			r := p.owner.call(http.MethodPost, p.at+"/credentials", object{"identity": "reader", "key": keyOf(p.reader), "bypass_denied": false})
			refused(t, "without the statement", r, http.StatusUnprocessableEntity, "validation_failed")
		})
	})

	t.Run("a new credential without a right", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for identity, states := range map[string][2][]string{
			"maintenance": {{"maintenance current", "maintenance untested", "reader current"}, {"maintenance previous", "maintenance untested", "reader untested"}},
			"reader":      {{"maintenance current", "reader current", "reader untested"}, {"maintenance untested", "reader previous", "reader untested"}},
		} {
			p := s.register(s.organization())
			before := p.test()
			unknown := s3test.Key{ID: unique("unknown"), Secret: "marked-secret-key", Token: "marked-session-token"}
			p.owner.must(http.MethodPost, p.at+"/credentials", object{"identity": identity, "key": keyOf(unknown), "bypass_denied": true})
			got := p.test()
			told(t, "a new "+identity, got, "test_failed", "failed", "right_missing")
			p.expect("a new "+identity, states[0]...)
			if !reflect.DeepEqual(got.Reader, before.Reader) || !reflect.DeepEqual(got.Maintenance, before.Maintenance) {
				t.Errorf("a new %s changes the ones in force from %+v %+v to %+v %+v", identity, before.Reader, before.Maintenance, got.Reader, got.Maintenance)
			}
			s.store.Allow(unknown, s3test.Maintenance)
			s.store.Become(s3test.Kind{Locks: true})
			told(t, "a storage that locks", p.test(), "test_failed", "failed", "locked")
			p.expect("a storage that locks", states[1]...)
			s.store.Become(s3test.Kind{})
		}

		p := s.register(s.organization())
		p.test()
		s.store.At(1, func() http.HandlerFunc { return s3test.Fail(http.StatusForbidden, "AccessDenied", "Access Denied.") })
		told(t, "the one in force", p.test(), "test_failed", "failed", "right_missing")
		s.store.Before(nil)
		p.expect("the one in force", "maintenance untested", "reader current")
	})

	t.Run("a storage that lies", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for problem, c := range map[string]struct {
			kind     s3test.Kind
			requests int
		}{
			"wrong_content": {s3test.Kind{OtherContent: true}, 2},
			"no_versions":   {s3test.Kind{SameVersion: true}, 7},
			"version_gone":  {s3test.Kind{DeletesAnyway: true}, wholeTest - 1},
		} {
			p := s.register(s.organization())
			p.test()
			s.store.Become(c.kind)
			before := len(p.seen())
			told(t, problem, p.test(), "test_failed", "failed", problem)
			s.store.Become(s3test.Kind{})
			if asked := len(p.seen()) - before; asked != c.requests {
				t.Errorf("%s: the storage got %d requests, want %d", problem, asked, c.requests)
			}
			p.expect(problem, "maintenance untested", "reader untested")
		}
	})

	t.Run("what a later test finds", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		p.test()
		s.store.At(3, func() http.HandlerFunc { return s3test.Vanish })
		told(t, "no answer", p.test(), "test_failed", "failed", "no_answer")
		p.expect("no answer", "maintenance current", "reader current")
		s.store.Before(nil)
		s.store.Become(s3test.Kind{Locks: true})
		told(t, "a lock", p.test(), "test_failed", "failed", "locked")
		p.expect("a lock", "maintenance untested", "reader untested")
		s.store.Become(s3test.Kind{})
		p.test()
		s.store.Allow(p.maintenance, s3test.Rights{Writes: true, Deletes: true, DeletesVersions: true})
		told(t, "more rights", p.test(), "test_failed", "failed", "can_delete_versions")
		p.expect("more rights", "maintenance failed", "reader current")
	})

	t.Run("another address", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		p.test()
		change := func(body object) storages.Storage {
			t.Helper()
			return read[storages.Storage](t, p.owner.must(http.MethodPatch, p.at, body))
		}
		if now := change(object{"name": "Another", "address": "HTTPS://S3.example.com:443/"}); now.Name != "Another" || now.State != "tested" || now.Address != s3test.Address {
			t.Errorf("the same address with another name = %s %s %s", now.Name, now.State, now.Address)
		}
		p.expect("after the same address", "maintenance current", "reader current")
		now := change(object{"address": s3test.Second})
		if now.Name != "Another" || now.State != "not_tested" || now.TestedAt != nil || now.Abilities != (probe.Abilities{}) || now.LastTest != nil {
			t.Errorf("after another address: %+v", now)
		}
		p.expect("after another address", "maintenance untested", "reader untested")
		before := len(p.seen())
		told(t, "at the other address", p.test(), "tested", "passed", "")
		for _, request := range p.seen()[before:] {
			if request.Host != "s3-second.example.com" {
				t.Errorf("a request to the old address: %s", request)
			}
		}
		reached, release := s.store.Hold(t, 2)
		p.sends()
		<-reached
		for name, r := range map[string]answer{
			"another address":  p.owner.call(http.MethodPatch, p.at, object{"address": s3test.Address}),
			"another name":     p.owner.call(http.MethodPatch, p.at, object{"name": "Renamed"}),
			"a new credential": p.owner.call(http.MethodPost, p.at+"/credentials", object{"identity": "reader", "key": keyOf(p.reader), "bypass_denied": true}),
			"another test":     p.owner.call(http.MethodPost, p.at+"/tests", nil),
		} {
			refused(t, name+" during a test", r, http.StatusConflict, "test_running")
		}
		release()
		s.tested()
	})

	t.Run("a removed storage", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		p.test()
		name := p.now().Name
		p.owner.must(http.MethodDelete, p.at, nil)
		if now := p.now(); now.State != "removed" || now.RemovedAt == nil {
			t.Errorf("after the removal: %s %v", now.State, now.RemovedAt)
		}
		s.unchanged("a removed storage", func() {
			for what, r := range map[string]answer{
				"a change":         p.owner.call(http.MethodPatch, p.at, object{"name": "Another"}),
				"a removal":        p.owner.call(http.MethodDelete, p.at, nil),
				"a new credential": p.owner.call(http.MethodPost, p.at+"/credentials", object{"identity": "reader", "key": keyOf(p.reader), "bypass_denied": true}),
				"a test":           p.owner.call(http.MethodPost, p.at+"/tests", nil),
			} {
				refused(t, what+" after the removal", r, http.StatusConflict, "storage_removed")
			}
		})
		list := func(query string) (ids []string) {
			t.Helper()
			for _, one := range read[struct{ Data []storages.Storage }](t, p.owner.must(http.MethodGet, "/api/v1/orgs/"+s.home.slug+"/storages"+query, nil)).Data {
				ids = append(ids, one.ID)
			}
			return ids
		}
		if len(list("")) != 0 || !slices.Equal(list("?removed=true"), []string{p.id}) {
			t.Errorf("the lists have %v and %v", list(""), list("?removed=true"))
		}
		refused(t, "an unknown list", p.owner.call(http.MethodGet, "/api/v1/orgs/"+s.home.slug+"/storages?removed=yes", nil), http.StatusUnprocessableEntity, "validation_failed")
		if found := s.check(s.home, object{"bucket": p.bucket}); !found.Usable || found.UsedBy != nil {
			t.Errorf("the bucket of a removed storage: %+v", found)
		}
		r := s.saves(s.home, object{"bucket": p.bucket, "name": name})
		if r.StatusCode != http.StatusCreated {
			t.Fatalf("the same bucket and name again = %d %s", r.StatusCode, r.body)
		}
		again := read[storages.Storage](t, r)
		if found := s.check(s.home, object{"bucket": p.bucket}); found.Usable || found.UsedBy == nil || found.UsedBy.ID != again.ID || found.UsedBy.Name != name {
			t.Errorf("a bucket in use: %+v", found)
		}
		refused(t, "a bucket in use", s.saves(s.home, object{"bucket": p.bucket}), http.StatusConflict, "bucket_in_use")
		refused(t, "a name in use", s.saves(s.home, object{"name": strings.ToUpper(name)}), http.StatusConflict, "name_taken")
	})

	t.Run("the host of a bucket", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		s.operate("record-address", "https://"+s3test.Domain, s3test.Provider)
		name := strings.Replace(s.bucket(s.home), "bucket", "s3bucket", 1)
		s.operate("record-bucket", s3test.Provider, name, s.home.slug)
		reader, maintenance := s.store.NewKey("reader", s3test.Reader), s.store.NewKey("maintenance", s3test.Maintenance)
		made := read[storages.Storage](t, s.saves(s.home, object{
			"bucket": name, "address": "https://" + s3test.Domain, "addressing": "virtual_host", "prefix": "", "reader": keyOf(reader), "maintenance": keyOf(maintenance),
		}))
		p := place{scene: s, org: s.home, owner: s.person(s.home, "admin"), id: made.ID, at: "/api/v1/orgs/" + s.home.slug + "/storages/" + made.ID, reader: reader, maintenance: maintenance}
		got := p.test()
		told(t, "a bucket in front of the host", got, "tested", "passed", "")
		for _, request := range p.seen() {
			if request.Host != name+"."+s3test.Domain || request.Path != "/"+got.LastTest.Object {
				t.Errorf("a request goes to %s%s", request.Host, request.Path)
			}
		}
		refused(t, "a bucket with a dot", s.saves(s.home, object{"bucket": "with.dot", "addressing": "virtual_host"}), http.StatusUnprocessableEntity, "validation_failed")
	})

	t.Run("too many tests", underEveryIsolation(func(t *testing.T, s *scene) {
		p := s.register(s.home)
		reached, release := s.store.Hold(t, 1)
		p.unattended = true
		tabs := []*browser{p.owner, p.owner.alsoSignedIn(), s.person(s.home, "admin")}
		var orders []func() answer
		for _, tab := range tabs {
			orders = append(orders, func() answer { return tab.call(http.MethodPost, p.at+"/tests", nil) })
		}
		if got := s.together(orders...); !slices.Equal(got, []int{http.StatusAccepted, http.StatusConflict, http.StatusConflict}) {
			t.Errorf("three tests of one storage at once: %v", got)
		}
		<-reached
		release()
		s.tested()
		s.store.Before(nil)
		for range 9 {
			p.sends()
			s.tested()
		}
		var last answer
		s.savesNothing("the eleventh test", func() { last = p.order() })
		if refused(t, "the eleventh test in an hour", last, http.StatusTooManyRequests, "too_many_storage_tests"); last.Header.Get("Retry-After") == "" {
			t.Error("the refusal does not say when the next one can run")
		}
		if wait, err := strconv.Atoi(last.Header.Get("Retry-After")); err != nil || wait < 3000 || wait > 3601 {
			t.Errorf("the next test can run in %d seconds: %v", wait, err)
		}
		other := s.register(s.other)
		told(t, "a test of another organization", other.test(), "tested", "passed", "")
		if _, err := s.owner.Exec(t.Context(), `ALTER TABLE storage_tests DISABLE TRIGGER storage_tests_stay; UPDATE storage_tests SET started_at = started_at - interval '1 hour'`); err != nil {
			t.Fatal(err)
		}
		told(t, "an hour later", p.test(), "tested", "passed", "")
	}))

	t.Run("their events", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p, other := s.register(s.home), s.register(s.home)
		other.test()
		p.test()
		p.owner.must(http.MethodPatch, p.at, object{"name": "Another"})
		type listed struct {
			Data []struct {
				Action, Result string
				Target         struct{ ID string }
			}
		}
		at := "/api/v1/orgs/" + s.home.slug + "/audit-events"
		var actions []string
		for _, event := range read[listed](t, p.owner.must(http.MethodGet, at+"?target="+p.id, nil)).Data {
			actions = append(actions, event.Action+" "+event.Result)
		}
		if want := []string{"storage.update done", "storage.test_result done", "storage.test intent", "storage.create done"}; !slices.Equal(actions, want) {
			t.Errorf("the history is %q, want %q", actions, want)
		}
		if found := read[listed](t, p.owner.must(http.MethodGet, at+"?result=intent", nil)).Data; len(found) != 2 || found[0].Target.ID != p.id {
			t.Errorf("the intents are %+v", found)
		}
		refused(t, "a wrong target", p.owner.call(http.MethodGet, at+"?target=x", nil), http.StatusUnprocessableEntity, "validation_failed")
	})

	t.Run("a value that is not usable", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		key := func(change object) object {
			body := keyOf(s.store.NewKey("reader", s3test.Reader))
			for field, value := range change {
				body[field] = value
			}
			return body
		}
		for field, values := range map[string][]any{
			"provider":                 {"", "aws", "Minio", "minio-", "minio--a", "-minio", "minio/a"},
			"address":                  {"", "http://s3.example.com", "s3.example.com", "https://", "https://user@s3.example.com", "https://s3.example.com/path", "https://s3.example.com?a", "https://s3.example.com#a", "https://s3.example.com:0", "https://s3.example.com:", "https://[::1]", "https://s3_a.example.com"},
			"bucket":                   {"", "ab", "Bucket", "a/b", "-ab", "ab-", strings.Repeat("a", 64), "../a"},
			"prefix":                   {"a", "/", "/a/", "a//b/", "../", "a/../", ".a/", "a b/", "a?/", strings.Repeat("a", 512) + "/"},
			"region":                   {"", "US", "a/b", "a b", strings.Repeat("a", 51)},
			"addressing":               {"", "virtual"},
			"name":                     {"", strings.Repeat("a", 101)},
			"bypass_denied":            {false},
			"reader.access_key_id":     {key(object{"access_key_id": ""}), key(object{"access_key_id": "a/b"}), key(object{"access_key_id": "a b"}), key(object{"access_key_id": "a,b"}), key(object{"access_key_id": "a=b"}), key(object{"access_key_id": strings.Repeat("a", 129)})},
			"reader.secret_access_key": {key(object{"secret_access_key": ""}), key(object{"secret_access_key": "a\nb"}), key(object{"secret_access_key": strings.Repeat("a", 257)})},
			"reader.session_token":     {key(object{"session_token": ""}), key(object{"session_token": "a\nb"})},
			"reader.expires_at":        {key(object{"expires_at": time.Now().Add(-time.Minute).Format(time.RFC3339)})},
		} {
			for _, value := range values {
				change := object{field: value}
				if inner, _, nested := strings.Cut(field, "."); nested {
					change = object{inner: value}
				}
				s.savesNothing(field, func() {
					r := s.saves(s.home, change)
					if refused(t, fmt.Sprintf("%s %.20v", field, value), r, http.StatusUnprocessableEntity, "validation_failed"); strings.Count(r.body, `"field":`) != 1 || !strings.Contains(r.body, `"field":"`+field+`"`) {
						t.Errorf("%s %.20v: %s", field, value, r.body)
					}
				})
			}
		}
		for _, field := range []string{"access_key_id", "secret_access_key", "session_token", "expires_at"} {
			body := key(nil)
			delete(body, field)
			r := s.saves(s.home, object{"reader": body})
			if refused(t, "without "+field, r, http.StatusUnprocessableEntity, "validation_failed"); !strings.Contains(r.body, `"field":"reader.`+field+`"`) {
				t.Errorf("without %s: %s", field, r.body)
			}
		}
	})
}
