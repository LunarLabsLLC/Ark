package app_test

import (
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/queue"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs/worker"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

const (
	halfway  = 6
	mixed    = "23P01"
	twice    = "23505"
	missing  = "23502"
	openJobs = `SELECT count(*)::text FROM jobs WHERE finished_at IS NULL`
)

func TestA10Jobs(t *testing.T) {
	t.Run("job-take-without-answer", takeWithoutAnswer)
	t.Run("job-result-without-answer", resultWithoutAnswer)

	t.Run("job-taken-once", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		s.stop()
		first, second := s.another(), s.another()
		var places []place
		for range 2 * worker.AtOnce {
			places = append(places, s.register(s.organization()))
		}
		reached, release := s.store.HoldAll(t)
		for _, p := range places {
			p.sends()
			await(t, reached)
		}
		waiting := s.register(s.organization())
		waiting.sends()
		first.sweeps()
		second.sweeps()
		if shared := s.value(`SELECT string_agg(number::text, ' and ') FROM (SELECT count(*) AS number FROM job_attempts GROUP BY worker_id) each`); shared != "2 and 2" {
			t.Errorf("the servers took %s jobs, want 2 and 2", shared)
		}
		for _, p := range places {
			toldJob(t, "while two servers look", p.job(), "running", "open", true)
		}
		toldJob(t, "without a place", waiting.job(), "queued", "none", false)
		places = append(places, waiting)
		release()
		s.tested()

		s.store.Before(nil)
		first.stop()
		second.stop()
		for range 12 {
			p := s.register(s.organization())
			p.sends()
			places = append(places, p)
		}
		s.atOnce(3, func(int) { s.another() })
		s.tested()
		for i, p := range places {
			name := fmt.Sprintf("job %d", i)
			got := p.now()
			told(t, name, got, "tested", "passed", "")
			toldJob(t, name, p.job(), "succeeded", "succeeded", false)
			if seen := p.seen(); len(seen) != wholeTest {
				t.Errorf("%s: the storage got %d requests, want %d", name, len(seen), wholeTest)
			}
			if events, want := p.outcomes(got.LastTest.ID), []string{"storage.test intent", "storage.test_result done"}; !slices.Equal(events, want) {
				t.Errorf("%s: the events are %q, want %q", name, events, want)
			}
		}
		if counts, want := s.value(`SELECT (SELECT count(*) FROM jobs) || ' ' || (SELECT count(*) FROM job_attempts) || ' ' || (SELECT count(*) FROM reservations WHERE stopped_how = 'reported')`), fmt.Sprintf("%[1]d %[1]d %[1]d", len(places)); counts != want {
			t.Errorf("there are %s jobs, attempts and places given back, want %s", counts, want)
		}
		refusedBy(t, s.pool, twice, `INSERT INTO job_attempts (job_id, organization_id, worker_id, lease_until) SELECT job_id, organization_id, worker_id, now() FROM job_attempts LIMIT 1`)
		const reserve = `INSERT INTO reservations (organization_id, place, mode, attempt_id) SELECT organization_id, $1, $2, id FROM job_attempts ORDER BY id LIMIT 1 OFFSET $3`
		s.run(reserve, "together", "shared", 0)
		s.run(reserve, "together", "shared", 1)
		s.run(reserve, "alone", "exclusive", 0)
		refusedBy(t, s.pool, mixed, reserve, "together", "exclusive", 2)
		refusedBy(t, s.pool, mixed, reserve, "alone", "shared", 1)
		refusedBy(t, s.pool, twice, reserve, "alone", "exclusive", 1)
	})

	t.Run("job-lost-is-unknown", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		leases := make(chan time.Time, 100)
		s.store.Before(func(s3test.Request) http.HandlerFunc {
			var until time.Time
			var left time.Duration
			if err := s.pool.QueryRow(t.Context(), `SELECT lease_until, lease_until - clock_timestamp() FROM job_attempts WHERE outcome IS NULL`).Scan(&until, &left); err != nil {
				t.Error(err)
			}
			if left > 2*time.Minute || left < time.Minute {
				t.Errorf("at a request the lease ends in %s, want 2 minutes", left)
			}
			leases <- until
			return nil
		})
		s.register(s.home).test()
		close(leases)
		if renewed := len(leases); renewed != wholeTest {
			t.Errorf("a whole test sent %d requests, want %d", renewed, wholeTest)
		}
		before := <-leases
		for until := range leases {
			if !until.After(before) {
				t.Errorf("a request does not renew the lease: it ends at %s, and before at %s", until, before)
			}
			before = until
		}

		p := s.register(s.home)
		reached, release := s.store.Hold(t, halfway)
		p.sends()
		await(t, reached)
		other := s.another()
		other.sweeps()
		toldJob(t, "with a lease", p.job(), "running", "open", true)
		other.endLeases()
		lost := p.job()
		toldJob(t, "after its lease", lost, "unknown", "lost", true)
		told(t, "after its lease", p.now(), "test_unknown", "unknown", "")
		if !p.isOpen(lost.ID) {
			t.Error("a job that nobody knows the end of is not in the list of open ones")
		}
		release()
		s.waits("the first server to report", `SELECT EXISTS (SELECT 1 FROM late_results)`)
		for range 2 {
			s.sweeps()
			other.sweeps()
		}
		if seen := p.seen(); len(seen) != halfway {
			t.Errorf("a job without a lease goes on: the storage got %d requests, want %d", len(seen), halfway)
		}
		if tries := s.value(`SELECT count(*)::text FROM job_attempts WHERE job_id = $1`, lost.ID); tries != "1" || p.job().State != "unknown" {
			t.Errorf("the job is %s after %s attempts, so something repeats it", p.job().State, tries)
		}
		late := s.register(s.home)
		tx := s.locks(`SELECT 1 FROM bucket_owners WHERE bucket = $1 FOR UPDATE`, late.bucket)
		late.sends()
		s.waitsFor(tx)
		other.endLeases()
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		s.waits("the late result", `SELECT count(*) = 2 FROM late_results`)
		if seen := late.seen(); len(seen) != 0 {
			t.Errorf("a job that lost its lease before its credential was open sent %d requests", len(seen))
		}
		refusedBy(t, s.pool, historyStays, `UPDATE jobs SET state = 'queued'`)
		refusedBy(t, s.pool, historyStays, `UPDATE job_attempts SET outcome = NULL, finished_at = NULL`)
	})

	t.Run("job-reservation-stays", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		s.stop()
		dataDir := t.TempDir()
		kill := s.processOn(dataDir)
		reached, release := s.store.Hold(t, halfway)
		p.sends()
		await(t, reached)
		beside := s.anotherOn(dataDir)
		beside.sweeps()
		if gone := s.value(`SELECT count(*)::text FROM workers WHERE gone_at IS NOT NULL`); gone != "0" {
			t.Errorf("%s of two servers that run on one data directory are recorded as gone", gone)
		}
		beside.stop()
		kill()
		release()
		s.store.Before(nil)

		elsewhere := s.another()
		elsewhere.endLeases()
		lost := p.job()
		toldJob(t, "after the crash", lost, "unknown", "lost", true)
		p.sends()
		time.Sleep(3 * time.Second)
		elsewhere.sweeps()
		toldJob(t, "the next one at the same place", p.job(), "queued", "none", false)
		for _, change := range []string{
			`released_at = now()`,
			`stopped_how = 'process_gone', released_at = now()`,
			`reconciled_at = now(), real_state = '{}', released_at = now()`,
			`stopped_how = 'process_gone', reconciled_at = now(), released_at = now()`,
			`stopped_how = 'credential_refused', reconciled_at = now(), real_state = '{}', released_at = now()`,
		} {
			refusedBy(t, s.pool, checkFails, `UPDATE reservations SET `+change+` WHERE released_at IS NULL`)
		}
		if seen := p.seen(); len(seen) != halfway {
			t.Errorf("while the place is reserved the storage got %d requests, want %d", len(seen), halfway)
		}

		back := s.anotherOn(dataDir)
		back.sweeps()
		s.tested()
		told(t, "after the server is back", p.now(), "tested", "passed", "")
		all := p.jobs("")
		if len(all) != 2 || all[1].ID != lost.ID || all[1].State != "unknown" || all[1].PlaceReserved || !p.isOpen(lost.ID) {
			t.Errorf("after the server is back the jobs are %+v", all)
		}
		if how := s.value(`
			SELECT r.stopped_how || ' ' || (r.real_state -> 'left' = t.remains AND jsonb_array_length(t.remains) > 0) || ' ' || (r.reconciled_at IS NOT NULL)
			FROM reservations r JOIN job_attempts a ON a.id = r.attempt_id JOIN jobs j ON j.id = a.job_id JOIN storage_tests t ON t.id = j.storage_test_id WHERE j.id = $1`, lost.ID); how != "process_gone true true" {
			t.Errorf("the place was given back with %s", how)
		}
		refusedBy(t, s.pool, historyStays, `UPDATE reservations SET released_at = NULL`)
	})

	t.Run("job-late-result", func(t *testing.T) {
		t.Parallel()
		for outcome, number := range map[string]int{"cancelled": halfway, "succeeded": wholeTest} {
			for name, swept := range map[string]bool{"closed": true, "not closed yet": false} {
				s := populate(t)
				p := s.register(s.home)
				reached, release := s.store.Hold(t, number)
				p.sends()
				await(t, reached)
				if swept {
					s.endLeases()
				} else if _, err := s.owner.Exec(t.Context(), `UPDATE job_attempts SET lease_until = clock_timestamp()`); err != nil {
					t.Fatal(err)
				}
				tables := []string{"jobs", "job_attempts", "storage_tests", "storage_credentials", "storages", "audit_events"}
				before := s.state(s.owner, tables...)
				release()
				s.waits("the late result", `SELECT EXISTS (SELECT 1 FROM late_results)`)
				if after := s.state(s.owner, tables...); after != before {
					t.Errorf("a late %s of an attempt that is %s changes:\n%s", outcome, name, difference(before, after))
				}
				s.sweeps()
				got := p.job()
				toldJob(t, "a late "+outcome, got, "unknown", "lost", false)
				told(t, "a late "+outcome, p.now(), "test_unknown", "unknown", "")
				p.expect("a late "+outcome, "maintenance untested", "reader untested")
				if got.LateResult == nil || got.LateResult.Outcome != outcome {
					t.Errorf("the late result is %+v, want %s", got.LateResult, outcome)
				}
				if kept := s.value(`SELECT (jsonb_array_length(l.fields -> 'left') > 0 AND l.fields = r.real_state)::text FROM late_results l JOIN reservations r USING (attempt_id) WHERE r.stopped_how = 'reported'`); kept != "true" {
					t.Error("what the late result left is not kept")
				}
				refusedBy(t, s.pool, permissionDenied, `UPDATE late_results SET outcome = 'failed'`)
				refusedBy(t, s.pool, permissionDenied, `DELETE FROM late_results`)
				refusedBy(t, s.owner, historyStays, `UPDATE late_results SET outcome = 'failed'`)
				s.store.Before(nil)
				told(t, "the next test", p.test(), "tested", "passed", "")
			}
		}
	})
}

func TestA1Jobs(t *testing.T) {
	t.Run("job-right-ends-while-waiting", underEveryIsolation(func(t *testing.T, s *scene) {
		s.stop()
		for name, c := range map[string]struct {
			revoke string
			reason string
		}{
			"nothing":                         {`SELECT 1 WHERE $1::text <> ''`, ""},
			"another role":                    {`UPDATE memberships SET role_id = (SELECT id FROM roles WHERE organization_id IS NULL AND key = 'operator') WHERE user_id = $1`, "permission_denied"},
			"the end of the membership":       {`DELETE FROM memberships WHERE user_id = $1`, "not_found"},
			"the end of the session":          {`DELETE FROM sessions WHERE user_id = $1`, "unauthenticated"},
			"a sign-in that is an hour old":   {`UPDATE sessions SET authenticated_at = now() - interval '61 minutes' WHERE user_id = $1`, "recent_sign_in_required"},
			"a session that has just expired": {`UPDATE sessions SET expires_at = now() WHERE user_id = $1`, "unauthenticated"},
		} {
			for when, during := range map[string]bool{"before it is taken": false, "while it is being taken": true} {
				p := s.register(s.organization())
				p.sends()
				toldJob(t, name, p.job(), "queued", "none", false)
				var taker *scene
				if during {
					tx := s.locks(`SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, p.org.id)
					taker = s.another()
					s.waitsFor(tx)
					if _, err := tx.Exec(t.Context(), c.revoke, p.owner.userID); err != nil {
						t.Fatal(err)
					}
					if err := tx.Commit(t.Context()); err != nil {
						t.Fatal(err)
					}
				} else {
					s.run(c.revoke, p.owner.userID)
					taker = s.another()
				}
				s.tested()
				taker.stop()
				name := name + " " + when
				watcher := p
				watcher.owner = s.person(p.org, "viewer")
				got := watcher.job()
				if c.reason == "" {
					toldJob(t, name, got, "succeeded", "succeeded", false)
					continue
				}
				toldJob(t, name, got, "cancelled", "none", false)
				told(t, name, watcher.now(), "not_tested", "stopped", "right_ended")
				if seen := p.seen(); len(seen) != 0 {
					t.Errorf("%s: the storage got %d requests", name, len(seen))
				}
				if events, want := p.outcomes(*got.TestID), []string{"storage.test intent", "storage.test_result refused " + c.reason}; !slices.Equal(events, want) {
					t.Errorf("%s: the events are %q, want %q", name, events, want)
				}
				if done := s.value(`SELECT count(*)::text FROM reservations WHERE organization_id = $1`, p.org.id); done != "0" {
					t.Errorf("%s: the job reserved %s places", name, done)
				}
			}
		}
	}))
}

func TestA4Jobs(t *testing.T) {
	t.Run("job-intent-and-result", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		s.stop()
		s.auditFails(func() {
			refused(t, "an order without an event", p.order(), http.StatusInternalServerError, "internal_error")
		})
		if waiting := s.value(openJobs); waiting != "0" {
			t.Errorf("without an intent %s jobs wait", waiting)
		}
		const add = `INSERT INTO jobs (organization_id, kind, priority, place, storage_test_id, intent_id, not_after) SELECT organization_id, 'storage_test', 10, 'x', storage_test_id, $1, now() FROM jobs`
		p.sends()
		refusedBy(t, s.pool, missing, add, nil)
		refusedBy(t, s.pool, permissionDenied, `UPDATE jobs SET intent_id = gen_random_uuid()`)
		queued := p.job()
		toldJob(t, "before anything runs", queued, "queued", "none", false)
		if longest := queued.NotAfter.Sub(queued.CreatedAt); longest != 30*time.Minute {
			t.Errorf("a job waits for %s, want 30 minutes", longest)
		}
		intent := []string{"storage.test intent"}
		if events := p.outcomes(*queued.TestID); !slices.Equal(events, intent) || !p.isOpen(queued.ID) || queued.OrderedBy != p.owner.name {
			t.Errorf("before anything runs the events are %q, the job of %s is open: %v", events, queued.OrderedBy, p.isOpen(queued.ID))
		}

		dataDir := t.TempDir()
		reached, release := s.store.Hold(t, halfway)
		kill := s.processOn(dataDir)
		await(t, reached)
		kill()
		release()
		s.store.Before(nil)
		back := s.anotherOn(dataDir)
		back.sweeps()
		toldJob(t, "after the crash", p.job(), "running", "open", true)
		if events := p.outcomes(*queued.TestID); !slices.Equal(events, intent) || !p.isOpen(queued.ID) {
			t.Errorf("after the crash the events are %q and the job is open: %v", events, p.isOpen(queued.ID))
		}
		back.endLeases()
		unknown := p.job()
		toldJob(t, "after its lease", unknown, "unknown", "lost", false)
		if events := p.outcomes(*queued.TestID); !slices.Equal(events, append(intent, "storage.test_result unknown")) || !p.isOpen(queued.ID) {
			t.Errorf("after its lease the events are %q and the job is open: %v", events, p.isOpen(queued.ID))
		}

		next := p.test()
		if events, want := p.outcomes(next.LastTest.ID), append(intent, "storage.test_result done"); !slices.Equal(events, want) {
			t.Errorf("the events of the next test are %q, want %q", events, want)
		}
		if done := p.job(); done.ID == queued.ID || p.isOpen(done.ID) {
			t.Errorf("a job with a result is still open: %+v", done)
		}
		if after := p.jobs("?open=true"); len(after) != 1 || !reflect.DeepEqual(after[0], unknown) {
			t.Errorf("the open jobs are %+v, want only %+v", after, unknown)
		}
	})
}

func TestJobs(t *testing.T) {
	t.Run("a place kept for restores", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		reached, release := s.store.HoldAll(t)
		for range worker.AtOnce {
			s.register(s.organization()).sends()
			await(t, reached)
		}
		older, newer := s.register(s.organization()), s.register(s.organization())
		older.sends()
		newer.sends()
		if _, err := s.owner.Exec(t.Context(), `UPDATE jobs SET priority = $2 WHERE id = $1`, newer.job().ID, queue.ForRestores); err != nil {
			t.Fatal(err)
		}
		if key := await(t, reached); key != newer.maintenance.ID {
			t.Errorf("the kept place went to %s", key)
		}
		toldJob(t, "a restore", newer.job(), "running", "open", true)
		toldJob(t, "a check", older.job(), "queued", "none", false)
		release()
		s.tested()
	})

	t.Run("a limit for each organization", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		s.stop()
		for range 5 {
			s.register(s.home).sends()
		}
		most := make(chan int, 100)
		s.store.Before(func(s3test.Request) http.HandlerFunc {
			var running int
			if err := s.pool.QueryRow(t.Context(), `SELECT count(*) FROM jobs WHERE organization_id = $1 AND state = 'running'`, s.home.id).Scan(&running); err != nil {
				t.Error(err)
			}
			most <- running
			return nil
		})
		tx := s.locks(`SELECT 1 FROM organizations WHERE id = $1 FOR UPDATE`, s.home.id)
		s.another()
		s.another()
		s.waits("both servers to choose their jobs", `SELECT count(DISTINCT pid) = $1 FROM pg_locks WHERE NOT granted AND locktype IN ('tuple', 'transactionid') AND pid IN (
			SELECT pid FROM pg_locks WHERE relation = 'jobs'::regclass)`, 2*worker.AtOnce)
		if err := tx.Commit(t.Context()); err != nil {
			t.Fatal(err)
		}
		s.tested()
		s.store.Before(nil)
		close(most)
		together := map[int]int{}
		for running := range most {
			together[running]++
		}
		if together[queue.AtOnceForOrganization] == 0 || len(together) > queue.AtOnceForOrganization {
			t.Errorf("jobs of one organization that ran together, with the number of requests: %v, want at most %d", together, queue.AtOnceForOrganization)
		}
	})

	t.Run("a job that waited too long", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		s.stop()
		p.sends()
		if _, err := s.owner.Exec(t.Context(), `UPDATE jobs SET not_after = clock_timestamp()`); err != nil {
			t.Fatal(err)
		}
		other := s.another()
		s.tested()
		got := p.job()
		toldJob(t, "too late", got, "expired", "none", false)
		told(t, "too late", p.now(), "not_tested", "stopped", "expired")
		if events, want := p.outcomes(*got.TestID), []string{"storage.test intent", "storage.test_result failed"}; !slices.Equal(events, want) || len(p.seen()) != 0 {
			t.Errorf("a job that waited too long has the events %q and sent %d requests", events, len(p.seen()))
		}
		told(t, "the next test", p.seenFrom(other).test(), "tested", "passed", "")
	})

	t.Run("a server whose clock is behind", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		s.stop()
		s.run(`UPDATE sessions SET authenticated_at = now() - interval '50 minutes' WHERE user_id = $1`, p.owner.userID)
		p.sends()
		if _, err := s.owner.Exec(t.Context(), `CREATE FUNCTION public.clock_timestamp() RETURNS timestamptz LANGUAGE sql RETURN pg_catalog.clock_timestamp() + interval '15 minutes'`); err != nil {
			t.Fatal(err)
		}
		address := *s.db.application
		query := address.Query()
		query.Set("search_path", "public,pg_catalog")
		address.RawQuery = query.Encode()
		pool, err := pgxpool.New(t.Context(), address.String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		behind := s.anotherWith(t.TempDir(), pool)
		s.tested()
		got := p.job()
		toldJob(t, "by the clock of the database", got, "cancelled", "none", false)
		if events, want := p.outcomes(*got.TestID), []string{"storage.test intent", "storage.test_result refused recent_sign_in_required"}; !slices.Equal(events, want) {
			t.Errorf("65 minutes after the sign-in the events are %q, want %q", events, want)
		}
		refused(t, "an order 65 minutes after the sign-in", p.seenFrom(behind).order(), http.StatusForbidden, "recent_sign_in_required")
	})

	t.Run("a server that was recorded as gone", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		s.stop()
		a, err := app.Build(t.Context(), configure(t, s.db.application.String()), s.pool, s.Network(), jsonLog(&syncBuffer{}), "1.2.3-test")
		if err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- a.Serve(t.Context()) }()
		s.waits("the second server to start", `SELECT count(*) = 2 FROM workers`)
		if _, err := s.owner.Exec(t.Context(), `UPDATE workers SET gone_at = now()`); err != nil {
			t.Fatal(err)
		}
		p.sends()
		select {
		case err := <-ended:
			if !errors.Is(err, queue.ErrGone) {
				t.Errorf("a server that was recorded as gone stops with %v", err)
			}
		case <-time.After(20 * time.Second):
			t.Fatal("a server that was recorded as gone goes on")
		}
		toldJob(t, "after it stopped", p.job(), "queued", "none", false)
		if len(p.seen()) != 0 {
			t.Errorf("it sent %d requests", len(p.seen()))
		}
	})
}
