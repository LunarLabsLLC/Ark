package app_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/app"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/kit"
	"github.com/LunarLabsLLC/Ark/backend/internal/runner"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
	"github.com/LunarLabsLLC/Ark/packages/engine"
)

const liveKits = `SELECT count(*)::text FROM recovery_kits WHERE organization_id = $1 AND voided_at IS NULL`

func (k kept) handed() runner.Job {
	k.t.Helper()
	job, known := handedOver.Load(k.bucket + "/" + ownPrefix + k.name + "/")
	if !known {
		k.t.Fatalf("no engine got the repository %s", k.name)
	}
	return job.(runner.Job)
}

func (b *browser) hidden(o organization) (all string) {
	b.t.Helper()
	for _, path := range []string{kitPath, "/recovery-inventory", "/repositories", "/jobs", "/audit-events"} {
		r := b.call(http.MethodGet, o.at(path), nil)
		if r.StatusCode != http.StatusOK && r.StatusCode != http.StatusNotFound {
			b.t.Errorf("GET %s = %d %s", path, r.StatusCode, r.body)
		}
		all += r.body
	}
	return all
}

func TestG1(t *testing.T) {
	t.Run("kit-two-first-deliveries", underEveryIsolation(func(t *testing.T, s *scene) {
		for range 5 {
			o := s.organization()
			one, two := s.person(o, authz.RoleOwner), s.person(o, authz.RoleOwner)
			got := make([]answer, 2)
			s.atOnce(2, func(i int) { got[i] = []*browser{one, two}[i].call(http.MethodPost, o.at(kitPath), nil) })
			if got[0].StatusCode != http.StatusCreated {
				one, two, got[0], got[1] = two, one, got[1], got[0]
			}
			if got[0].StatusCode != http.StatusCreated {
				t.Fatalf("two first deliveries at once = %d %d", got[0].StatusCode, got[1].StatusCode)
			}
			refused(t, "the other of two first deliveries", got[1], http.StatusConflict, "already_delivered")
			won := read[kit.Delivery](t, got[0])
			if won.Kit.CustodianID != one.userID || s.value(liveKits, o.id) != "1" {
				t.Errorf("after two first deliveries there are %s, and the custodian is %s", s.value(liveKits, o.id), won.Kit.Custodian)
			}

			p := s.register(o)
			p.test()
			before := s.together(
				func() answer { return two.call(http.MethodPost, o.at(kitPath), nil) },
				func() answer { return p.wants("early") },
			)
			if !slices.Equal(before, []int{http.StatusConflict, http.StatusConflict}) {
				t.Errorf("a delivery and a repository beside a kit that nobody accepted = %v", before)
			}
			one.must(http.MethodPost, o.at(acceptancePath), acceptance(won.Password))
			at := s.together(
				func() answer { return two.call(http.MethodPost, o.at(kitPath), nil) },
				func() answer { return p.wants("first") },
			)
			if !slices.Equal(at, []int{http.StatusAccepted, http.StatusConflict}) || s.value(liveKits, o.id) != "1" {
				t.Errorf("a first delivery beside the creation of a repository = %v", at)
			}
		}
		for range 5 {
			o := s.organization()
			p := s.register(o)
			p.test()
			custodian, other := s.person(o, authz.RoleOwner), s.person(o, authz.RoleOwner)
			password := custodian.delivered(o)
			s.together(
				func() answer { return custodian.call(http.MethodPost, o.at(acceptancePath), acceptance(password)) },
				func() answer { return other.call(http.MethodDelete, o.at(kitPath), nil) },
				func() answer { return p.wants("one") },
			)
			ends := s.value(`SELECT k.accepted || ' ' || (SELECT count(*) FROM repositories r WHERE r.recovery_kit_id = k.id) FROM recovery_kits k WHERE organization_id = $1`, o.id)
			if !slices.Contains([]string{"false 0", "true 0", "true 1"}, ends) {
				t.Errorf("an acceptance, its end and a repository at once end with %q", ends)
			}
		}
	}))

	t.Run("kit-second-delivery", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		o := s.organization()
		custodian, other := s.person(o, authz.RoleOwner), s.person(o, authz.RoleOwner)
		again := func(name string) {
			t.Helper()
			s.unchanged(name, func() {
				for _, b := range []*browser{custodian, other} {
					refused(t, name, b.call(http.MethodPost, o.at(kitPath), nil), http.StatusConflict, "already_delivered")
				}
				const second = `INSERT INTO recovery_kits (organization_id, generation, sealed_password, custodian_id) VALUES ($1, $2, 'x', $3)`
				refusedBy(t, s.pool, twice, second, o.id, 1, other.userID)
				for _, generation := range []int{0, 2, -1} {
					refusedBy(t, s.pool, checkFails, second, o.id, generation, other.userID)
				}
			})
		}
		lost := custodian.delivered(o)
		again("a second delivery before the acceptance")
		refusedBy(t, s.pool, checkFails, `UPDATE recovery_kits SET voided_at = now() WHERE organization_id = $1`, o.id)
		other.must(http.MethodDelete, o.at(kitPath), nil)
		refused(t, "the end of a kit that is not there", other.call(http.MethodDelete, o.at(kitPath), nil), http.StatusNotFound, "not_found")
		password := custodian.delivered(o)
		if password == lost {
			t.Error("the delivery after a voided one has the same password")
		}
		s.unchanged("a voided password", func() {
			refused(t, "a voided password", custodian.call(http.MethodPost, o.at(acceptancePath), acceptance(lost)), http.StatusUnprocessableEntity, "validation_failed")
		})
		custodian.must(http.MethodPost, o.at(acceptancePath), acceptance(password))
		again("a second delivery after the acceptance")
		s.unchanged("an accepted kit", func() {
			for _, b := range []*browser{custodian, other} {
				refused(t, "the end of an accepted kit", b.call(http.MethodDelete, o.at(kitPath), nil), http.StatusConflict, "already_accepted")
			}
			refused(t, "a second acceptance", custodian.call(http.MethodPost, o.at(acceptancePath), acceptance(password)), http.StatusConflict, "already_accepted")
			refused(t, "a second acceptance by another owner", other.call(http.MethodPost, o.at(acceptancePath), acceptance(password)), http.StatusForbidden, "not_custodian")
			for change, code := range map[string]string{
				`accepted_at = NULL, account_holder = NULL`: historyStays, `voided_at = now(), voided_by = custodian_id`: historyStays,
				`sealed_password = 'x'`: permissionDenied, `custodian_id = '` + other.userID + `'`: permissionDenied,
			} {
				refusedBy(t, s.pool, code, `UPDATE recovery_kits SET `+change)
				refusedBy(t, s.owner, historyStays, `UPDATE recovery_kits SET `+change)
			}
			refusedBy(t, s.pool, permissionDenied, `DELETE FROM recovery_kits`)
			refusedBy(t, s.owner, historyStays, `DELETE FROM recovery_kits`)
		})
		p := s.register(o)
		p.test()
		p.orders("one").is("after the acceptance", "ready", "")
		again("a second delivery beside a repository")
	})

	t.Run("kit-accepted-by-custodian", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		o := s.organization()
		custodian, other := s.person(o, authz.RoleOwner), s.person(o, authz.RoleOwner)
		password := custodian.delivered(o)
		with := func(field string, value any) object {
			changed := acceptance(password)
			changed[field] = value
			return changed
		}
		for name, c := range map[string]struct {
			by     *browser
			body   object
			status int
			code   string
		}{
			"another owner":                    {other, acceptance(password), http.StatusForbidden, "not_custodian"},
			"an administrator":                 {s.person(o, "admin"), acceptance(password), http.StatusForbidden, "permission_denied"},
			"somebody of another organization": {s.person(s.other, authz.RoleOwner), acceptance(password), http.StatusNotFound, "not_found"},
			"a wrong password":                 {custodian, with("password", password[1:]), http.StatusUnprocessableEntity, "validation_failed"},
			"no password":                      {custodian, with("password", ""), http.StatusUnprocessableEntity, "validation_failed"},
			"other words":                      {custodian, with("duty", strings.ToUpper(kit.Duty)), http.StatusUnprocessableEntity, "validation_failed"},
			"no words":                         {custodian, with("duty", ""), http.StatusUnprocessableEntity, "validation_failed"},
			"nobody for the account":           {custodian, with("account_holder", " "), http.StatusUnprocessableEntity, "validation_failed"},
		} {
			s.unchanged(name, func() {
				refused(t, "an acceptance by or with "+name, c.by.call(http.MethodPost, o.at(acceptancePath), c.body), c.status, c.code)
			})
		}
		got := read[kit.Kit](t, custodian.must(http.MethodPost, o.at(acceptancePath), acceptance(password)))
		if got.State != "accepted" || got.CustodianID != custodian.userID || got.AcceptedAt == nil || got.AccountHolder == nil || *got.AccountHolder != accountHolder || got.Generation != 1 {
			t.Errorf("the accepted kit is %+v", got)
		}
	})

	t.Run("kit-shown-once", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		o := s.organization()
		custodian := s.person(o, authz.RoleOwner)
		s.sixMinutesPass(custodian)
		s.unchanged("a delivery without a new sign-in", func() {
			refused(t, "a delivery without a new sign-in", custodian.call(http.MethodPost, o.at(kitPath), nil), http.StatusForbidden, "recent_sign_in_required")
		})
		custodian.signedIn()
		r := custodian.must(http.MethodPost, o.at(kitPath), nil)
		if cache := r.Header.Get("Cache-Control"); cache != "private, no-store" || r.Header.Get("Etag")+r.Header.Get("Last-Modified")+r.Header.Get("Location") != "" {
			t.Errorf("a browser may keep the answer with the password: %q", r.Header)
		}
		password := read[kit.Delivery](t, r).Password
		if raw, err := base64.RawURLEncoding.DecodeString(password); err != nil || len(raw) != 32 {
			t.Errorf("the password has %d bytes: %v", len(raw), err)
		}
		secrets := marks{"the recovery password": password}
		later := func(when string) {
			t.Helper()
			for _, b := range []*browser{custodian, custodian.alsoSignedIn(), s.person(o, authz.RoleOwner)} {
				secrets.search(t, "an answer "+when, b.hidden(o)+b.call(http.MethodPost, o.at(kitPath), nil).body)
			}
		}
		later("after the delivery")
		secrets.search(t, "the answer to the acceptance", custodian.must(http.MethodPost, o.at(acceptancePath), acceptance(password)).body)
		p := s.register(o)
		p.test()
		k := p.orders("one")
		job := k.handed()
		if job.Recovery.Reveal() != password || job.Password.Reveal() == password || len(job.Password.Reveal()) != len(password) || job.Key.AccessKeyID.Reveal() != p.maintenance.ID {
			t.Error("the engine did not get the delivered password, another daily one and the maintenance identity")
		}
		secrets["the daily password"] = job.Password.Reveal()
		later("after a repository was made")
		secrets.search(t, "the answer about the repository", k.owner.must(http.MethodGet, k.at, nil).body)
		secrets.search(t, "the database", s.state(s.owner)+s.state(s.owner, "audit_events"))
		s.stop()
		secrets.searchLog(t, s.logs)
	})

	t.Run("repository-needs-accepted-kit", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		o := s.organization()
		p := s.register(o)
		custodian := s.person(o, authz.RoleOwner)
		if r := p.wants("one"); r.StatusCode != http.StatusConflict {
			t.Errorf("a repository in a storage without a test = %d", r.StatusCode)
		}
		p.test()
		sent := s.requestsTo(p.bucket)
		nothing := func(name string) {
			t.Helper()
			s.unchanged(name, func() {
				refused(t, "a repository "+name, p.wants("one"), http.StatusConflict, "kit_not_accepted")
			})
		}
		const direct = `INSERT INTO repositories (organization_id, storage_id, recovery_kit_id, kit_accepted, name, engine, sealed_password, created_by)
			SELECT organization_id, $2, id, $3, 'direct', 'restic', 'x', custodian_id FROM recovery_kits WHERE organization_id = $1`
		nothing("without a kit")
		custodian.delivered(o)
		nothing("with a kit that nobody accepted")
		refusedBy(t, s.pool, unknownParent, direct, o.id, p.id, true)
		refusedBy(t, s.pool, checkFails, direct, o.id, p.id, false)
		custodian.must(http.MethodDelete, o.at(kitPath), nil)
		nothing("with a voided kit")
		refusedBy(t, s.pool, unknownParent, direct, o.id, p.id, true)
		theirs := s.organization()
		s.acceptedKit(theirs)
		refusedBy(t, s.pool, unknownParent, strings.Replace(direct, "SELECT organization_id,", "SELECT '"+o.id+"',", 1), theirs.id, p.id, true)
		custodian.holdsKit(o)

		hosted := place{scene: s, org: o, owner: p.owner, id: read[storages.Storage](t, s.saves(o, object{"addressing": s3.VirtualHost})).ID}
		hosted.passes()
		all := len(s.store.Seen())
		s.unchanged("a repository in a storage with virtual_host addressing", func() {
			refused(t, "a repository in a storage with virtual_host addressing", hosted.wants("one"), http.StatusConflict, "addressing_unsupported")
		})
		if now := len(s.store.Seen()); now != all {
			t.Errorf("a refused repository sent %d requests", now-all)
		}

		s.stop()
		s.unattended = true
		k := p.orders("one")
		if now := s.requestsTo(p.bucket); now != sent {
			t.Errorf("ordering repositories sent %d requests", now-sent)
		}
		closed := s.closed()
		closed.waits("the closed server to take the job", `SELECT state <> 'creating' FROM repositories WHERE id = $1`, k.id)
		k.is("a repository whose gate closed while it waited", "cancelled", "gate_closed")
		if now := s.requestsTo(p.bucket); now != sent {
			t.Errorf("a closed gate sent %d requests", now-sent)
		}
		seen := p.seenFrom(closed)
		fresh := closed.organization()
		owner := closed.person(fresh, authz.RoleOwner)
		sealed := closed.sealedKit(fresh, owner.userID)
		closed.unchanged("a closed gate", func() {
			refused(t, "a delivery behind a closed gate", owner.call(http.MethodPost, fresh.at(kitPath), nil), http.StatusConflict, "gate_closed")
			refused(t, "an acceptance behind a closed gate", owner.call(http.MethodPost, fresh.at(acceptancePath), acceptance(sealed)), http.StatusConflict, "gate_closed")
			refused(t, "a repository behind a closed gate", seen.wants("two"), http.StatusConflict, "gate_closed")
		})
		s.unattended = false
		s.anotherOn(t.TempDir())
		if free := p.wants("one"); free.StatusCode != http.StatusAccepted {
			t.Errorf("the name of a repository that never started is not free: %d %s", free.StatusCode, free.body)
		}
	})

	t.Run("repository-interrupted-creation", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		o := s.organization()
		p := s.register(o)
		p.test()
		s.acceptedKit(o)
		s.stop()
		dataDir := t.TempDir()
		kill := s.processOn(dataDir)
		const config = 3
		reached, release := s.store.Hold(t, config)
		s.unattended = true
		k := p.orders("one")
		await(t, reached)
		kill()
		release()
		s.store.Before(nil)
		sent := s.requestsTo(p.bucket)

		after := s.another()
		after.endLeases()
		k.is("after the crash", "unknown", "")
		if state := k.jobState(); state != "unknown lost true" {
			t.Errorf("after the crash the job, its attempt and the reservation of the place are %q", state)
		}
		s.unchanged("the same name again", func() {
			refused(t, "the same name again", p.wants("one"), http.StatusConflict, "place_taken")
		})
		other := p.orders("two")
		for range 3 {
			after.sweeps()
		}
		other.is("another repository at a reserved place", "creating", "")
		if now := s.requestsTo(p.bucket); now != sent {
			t.Errorf("after the crash the storage got %d requests", now-sent)
		}
		refusedBy(t, s.pool, twice, `INSERT INTO jobs (organization_id, kind, priority, place, repository_id, intent_id, not_after)
			SELECT organization_id, kind, priority, place, repository_id, intent_id, not_after FROM jobs WHERE repository_id = $1`, k.id)
		refusedBy(t, s.pool, historyStays, `UPDATE repositories SET state = 'creating' WHERE id = $1`, k.id)
		back := s.anotherOn(dataDir)
		back.sweeps()
		s.tested()
		other.is("after the first server is back", "ready", "")
		k.is("after the first server is back", "unknown", "")
		if state := k.jobState(); state != "unknown lost false" {
			t.Errorf("after the first server is back the job, its attempt and the reservation of the place are %q", state)
		}
		refused(t, "the same name after the first server is back", p.wants("one"), http.StatusConflict, "place_taken")
		if recorded := k.recorded(); recorded != "repository.create intent, repository.create_result unknown" {
			t.Errorf("the events are %q", recorded)
		}
	})

	t.Run("a result that comes too late", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		o := s.organization()
		p := s.register(o)
		p.test()
		s.acceptedKit(o)
		const lastCopy = 8
		reached, release := s.store.Hold(t, lastCopy)
		s.unattended = true
		k := p.orders("one")
		await(t, reached)
		s.endLeases()
		release()
		s.waits("the late result", `SELECT EXISTS (SELECT 1 FROM late_results)`)
		got := k.is("after a late result", "unknown", "")
		if got.RepositoryID != nil || len(got.KeyFiles) != 0 || s.value(`SELECT count(*)::text FROM repository_keys`) != "0" {
			t.Errorf("a late result changes the repository: %+v", got)
		}
	})

	t.Run("repository-unknown-key-file", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		k := s.repositoryAt(s.organization())
		made := k.is("a new repository", "ready", "")
		if len(made.KeyFiles) != 2 || made.KeyFiles[0].Role != "daily" || made.KeyFiles[1].Role != "recovery" || len(made.UnknownKeyFiles)+len(made.MissingKeyFiles) != 0 || made.KeyFilesCheckedAt == nil {
			t.Errorf("a new repository is %+v", made)
		}
		const check, clean = ", repository.check_key_files intent, repository.check_key_files_result ", "repository.create intent, repository.create_result done"
		last := *made.KeyFilesCheckedAt
		told, inventory := clean, func() repositories.Repository {
			exported := read[repositories.Inventory](t, k.owner.must(http.MethodGet, k.org.at("/recovery-inventory"), nil))
			return exported.Repositories[0].Repository
		}
		expect := func(name, result string, unknown, missing []string) {
			t.Helper()
			before := s.requestsTo(k.bucket)
			got := k.checks()
			if !got.KeyFilesCheckedAt.After(last) {
				t.Errorf("%s: the last check is still the one of %s", name, last)
			}
			last = *got.KeyFilesCheckedAt
			for from, one := range map[string]repositories.Repository{"repository": got, "inventory": inventory()} {
				if !slices.Equal(one.UnknownKeyFiles, unknown) || !slices.Equal(one.MissingKeyFiles, missing) {
					t.Errorf("%s: the %s names the unknown key files %q and the missing ones %q, want %q and %q", name, from, one.UnknownKeyFiles, one.MissingKeyFiles, unknown, missing)
				}
			}
			if told += check + result; k.recorded() != told {
				t.Errorf("%s: the events are %q, want %q", name, k.recorded(), told)
			}
			if sent := s.requestsTo(k.bucket) - before; sent != 1 {
				t.Errorf("%s: a check sent %d requests", name, sent)
			}
		}
		none := []string{}
		expect("as it was made", "done", none, none)
		foreign, second := strings.Repeat("a", 64), strings.Repeat("b", 64)
		s.store.Put(k.path("keys/"+foreign), []byte("{}"))
		expect("a foreign key file", "failed", []string{foreign}, none)
		for _, c := range []struct {
			first   string
			unknown []string
		}{{"z", []string{foreign, s3.Other}}, {"!", []string{s3.Other}}} {
			filler := func(number int) string {
				return k.path("keys/" + c.first + strings.Repeat("x", 895) + fmt.Sprintf("%04d", number))
			}
			for number := range 1200 {
				s.store.Put(filler(number), nil)
			}
			expect("a foreign key file and 1200 others that start with "+c.first, "failed", c.unknown, none)
			for number := range 1200 {
				s.store.Forget(filler(number))
			}
		}
		s.store.Forget(k.path("keys/" + foreign))
		expect("without the foreign key file", "done", none, none)
		s.store.Allow(k.reader, s3test.Rights{NoLists: true})
		expect("a list that the storage refuses", "failed", []string{s3.Other}, none)
		s.store.Allow(k.reader, s3test.Reader)
		expect("a list again", "done", none, none)
		s.store.Before(func(s3test.Request) http.HandlerFunc { return s3test.Vanish })
		expect("a storage that does not answer", "failed", []string{s3.Other}, none)
		s.store.Before(nil)
		s.store.Put(k.path("keys/"+foreign), []byte("{}"))
		s.store.Put(k.path("keys/"+second), []byte("{}"))
		s.store.Put(k.path("keys/notes.txt"), []byte("{}"))
		s.store.Forget(k.path("keys/" + made.KeyFiles[1].Name))
		expect("more of them and one of Ark gone", "failed", []string{foreign, second, s3.Other}, []string{made.KeyFiles[1].Name})
		if details := s.value(`SELECT details::text FROM audit_events WHERE target_id = $1 AND action = 'repository.check_key_files_result' ORDER BY created_at DESC LIMIT 1`, k.id); !strings.Contains(details, foreign) || !strings.Contains(details, made.KeyFiles[1].Name) {
			t.Errorf("the event does not name the key files: %s", details)
		}
		if last := s.store.Seen()[len(s.store.Seen())-1]; last.Key != k.reader.ID || last.Method != http.MethodGet {
			t.Errorf("a check asks with %s", last)
		}
		unready := s.register(k.org)
		unready.test()
		insteadOf.Store(unready.bucket, stand(func(context.Context, runner.Job) engine.Result { return engine.Result{Code: engine.Failed} }))
		broken := unready.orders("two")
		refused(t, "a check of a repository that is not ready", broken.owner.call(http.MethodPost, broken.at+"/key-checks", nil), http.StatusConflict, "repository_not_ready")

		seen := k.now()
		reached, release := s.store.Hold(t, 1)
		s.unattended = true
		k.checks()
		await(t, reached)
		s.stop()
		release()
		if now := k.now(); !reflect.DeepEqual(now, seen) || !strings.HasSuffix(k.recorded(), check+"failed") {
			t.Errorf("a check that ended with its server left %+v and the events %q, want %+v", now, k.recorded(), seen)
		}
	})
}

func (s *scene) closed() *scene {
	s.t.Helper()
	cfg := configure(s.t, s.db.application.String())
	other := bare(s.t, launchWith(s.t, s.db, cfg, s.Network(), connect(s.t, s.db.application.String()), app.Build))
	other.outside, other.home, other.other = s.outside, s.home, s.other
	return other
}

func TestRepositories(t *testing.T) {
	t.Run("what can go wrong", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		fails := func(code engine.Code) stand {
			return func(context.Context, runner.Job) engine.Result { return engine.Result{Code: code} }
		}
		for name, c := range map[string]struct {
			before         func(p place)
			engine         stand
			state, problem string
		}{
			"something is there": {func(p place) { s.store.Put("/"+p.bucket+"/"+ownPrefix+"one/notes.txt", []byte("notes")) }, nil, "cancelled", "place_not_empty"},
			"restic fails":       {nil, fails(engine.Failed), "failed", "engine_failed"},
			"no socket":          {nil, fails(engine.NotConnected), "cancelled", "engine_unavailable"},
			"a lost unit":        {nil, fails(engine.NoUnit), "failed", "engine_unavailable"},
			"a closed engine":    {nil, fails(engine.Closed), "failed", "gate_closed"},
			"files that are not there": {nil, func(context.Context, runner.Job) engine.Result {
				return engine.Result{Code: engine.Complete, Repository: random(), Daily: random(), Recovery: random()}
			}, "failed", "storage_refused"},
			"another content": {nil, func(_ context.Context, job runner.Job) engine.Result {
				daily := random()
				at := "/" + job.Place.Bucket + "/" + job.Place.Prefix
				s.store.Put(at+"config", []byte("config"))
				s.store.Put(at+"keys/"+daily, []byte("another content"))
				return engine.Result{Code: engine.Complete, Repository: random(), Daily: daily, Recovery: random()}
			}, "failed", "copy_differs"},
			"the storage refuses the list": {func(p place) { s.store.Allow(p.maintenance, s3test.Rights{NoLists: true}) }, nil, "cancelled", "access_denied"},
		} {
			o := s.organization()
			p := s.register(o)
			p.test()
			s.acceptedKit(o)
			if c.before != nil {
				c.before(p)
			}
			if c.engine != nil {
				insteadOf.Store(p.bucket, c.engine)
			}
			k := p.orders("one")
			got := k.is(name, c.state, c.problem)
			if got.RepositoryID != nil || len(got.KeyFiles) != 0 {
				t.Errorf("%s: the repository is %+v", name, got)
			}
			again, removed := p.wants("one").StatusCode, p.owner.call(http.MethodDelete, p.at, nil).StatusCode
			if started := c.state != "cancelled"; (again == http.StatusConflict) != started || (removed == http.StatusConflict) != started {
				t.Errorf("%s: the same name again = %d and the end of the storage = %d", name, again, removed)
			}
		}
	})

	t.Run("a storage while Ark creates a repository", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		o := s.organization()
		p := s.register(o)
		p.test()
		s.acceptedKit(o)
		s.unattended = true
		reached, release := s.store.Hold(t, 2)
		k := p.orders("one")
		await(t, reached)
		s.unchanged("a storage while Ark creates a repository", func() {
			refused(t, "another address", p.owner.call(http.MethodPatch, p.at, object{"address": s3test.Second}), http.StatusConflict, "repository_creating")
			refused(t, "the end of the storage", p.owner.call(http.MethodDelete, p.at, nil), http.StatusConflict, "storage_has_repositories")
		})
		release()
		s.tested()
		k.is("in the end", "ready", "")
		p.owner.must(http.MethodPatch, p.at, object{"name": "Another", "address": s3test.Second})
		refused(t, "a repository after another address", p.wants("two"), http.StatusConflict, "storage_not_tested")
		if got := k.now(); !strings.HasPrefix(got.Location, s3test.Second+"/"+p.bucket+"/"+ownPrefix+"one/") {
			t.Errorf("the location is %s", got.Location)
		}
	})

	t.Run("the inventory", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		o := s.organization()
		owner := s.person(o, authz.RoleOwner)
		empty := read[repositories.Inventory](t, owner.must(http.MethodGet, o.at("/recovery-inventory"), nil))
		if empty.Kit != nil || len(empty.Repositories) != 0 || empty.Restic.SHA256 != engine.Digest || empty.Restic.Version != engine.Version {
			t.Errorf("an empty inventory is %+v", empty)
		}
		k := s.repositoryAt(o)
		got := read[repositories.Inventory](t, owner.must(http.MethodGet, o.at("/recovery-inventory"), nil))
		if got.Kit == nil || got.Kit.State != "accepted" || len(got.Repositories) != 1 || len(got.Repositories[0].KeyFiles) != 2 {
			t.Fatalf("the inventory is %+v", got)
		}
		one := got.Repositories[0]
		if len(one.Config) == 0 || one.Provider != s3test.Provider || one.Region != "us-east-1" || one.Repository.Location != s3test.Address+"/"+k.bucket+"/"+ownPrefix+"one/" {
			t.Errorf("the inventory has %+v", one)
		}
		for _, file := range one.KeyFiles {
			if sum(string(file.Contents)) != file.Name || (file.Generation != nil) != (file.Role == "recovery") {
				t.Errorf("the inventory has the key file %+v", file)
			}
		}
	})
}
