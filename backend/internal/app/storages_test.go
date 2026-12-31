package app_test

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/probe"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages/s3/s3test"
)

func (p place) facts(identity string) string {
	p.t.Helper()
	return p.value(`
		SELECT concat_ws(' ', state, 'write=' || can_write, 'delete=' || can_delete, 'versions=' || can_delete_versions) FROM storage_credentials
		WHERE storage_id = $1 AND identity = $2 ORDER BY created_at DESC LIMIT 1`, p.id, identity)
}

func (p place) neverUsable(name string) {
	p.t.Helper()
	for _, state := range []string{"current", "previous"} {
		for _, identity := range []string{"reader", "maintenance"} {
			if !strings.HasPrefix(p.facts(identity), "failed") {
				continue
			}
			refusedBy(p.t, p.scene.owner, checkFails, `UPDATE storage_credentials SET state = $2 WHERE storage_id = $1 AND identity = $3 AND state = 'failed'`, p.id, state, identity)
		}
	}
	if r := p.order(); r.StatusCode != http.StatusAccepted {
		refused(p.t, name+": a test with a refused credential", r, http.StatusConflict, "credential_missing")
	}
	p.tested()
}

var ownObject = regexp.MustCompile(`^` + regexp.QuoteMeta(ownPrefix) + `ark-test-[a-z2-7]{26}/object$`)

func TestA7(t *testing.T) {
	t.Run("storage-only-own-objects", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		names, number := map[string]bool{}, 0
		for broken := range wholeTest + 1 {
			for kind, fail := range map[string]http.HandlerFunc{"error": s3test.Fail(http.StatusInternalServerError, "InternalError", ""), "loss": s3test.Vanish} {
				p := s.register(s.organization())
				if broken > 0 {
					s.store.At(broken, func() http.HandlerFunc { return fail })
				}
				got := p.test()
				s.store.Before(nil)
				name := fmt.Sprintf("%s at request %d", kind, broken)
				if (got.State == "tested") != (broken == 0) {
					told(t, name, got, "test_failed", "failed", "no_answer")
				}
				unknown := slices.ContainsFunc(got.LastTest.Left, func(left probe.Left) bool { return left.ID == nil })
				if mayLeave := slices.Contains([]int{1, 5, 7, 10, 11, wholeTest}, broken); unknown != mayLeave {
					t.Errorf("%s: something unknown may be left: %v, and the test says %v", name, mayLeave, unknown)
				}
				object := got.LastTest.Object
				if !ownObject.MatchString(object) || names[object] {
					t.Errorf("%s: the object is %s", name, object)
				}
				names[object] = true
				for _, request := range p.seen() {
					number++
					if request.Host != "s3.example.com" || request.Path != "/"+p.bucket+"/"+object {
						t.Errorf("%s: a request outside the random name: %s", name, request)
					}
					for question := range request.Query {
						if !slices.Contains([]string{"versionId", "uploads", "uploadId", "partNumber", "retention", "legal-hold"}, question) {
							t.Errorf("%s: another question: %s", name, request)
						}
					}
					if (request.Query.Has("retention") || request.Query.Has("legal-hold")) && request.Method != http.MethodGet {
						t.Errorf("%s: a lock is set: %s", name, request)
					}
				}
			}
		}
		if number < 200 {
			t.Errorf("only %d requests were looked at", number)
		}
	})

	refusedAs := func(name, problem string, reader, maintenance s3test.Rights, readerIs, maintenanceIs string) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			p := s.registerWith(s.home, reader, maintenance)
			told(t, name, p.test(), "test_failed", "failed", problem)
			for identity, want := range map[string]string{"reader": readerIs, "maintenance": maintenanceIs} {
				if got := p.facts(identity); got != want {
					t.Errorf("%s: the credential of %s is %q, want %q", name, identity, got, want)
				}
			}
			p.neverUsable(name)
		})
	}
	refusedAs("storage-reader-can-delete", "reader_can_delete", s3test.Rights{Deletes: true}, s3test.Maintenance, "failed delete=true", "untested")
	refusedAs("storage-reader-can-write", "reader_can_write", s3test.Rights{Writes: true}, s3test.Maintenance, "failed write=true", "untested")

	t.Run("storage-one-key", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		key := s.store.NewKey("one", s3test.Maintenance)
		s.savesNothing("one key for everything", func() {
			body := object{"reader": keyOf(key), "maintenance": keyOf(key), "bucket": "any"}
			r := s.saves(s.home, body)
			if refused(t, "one key for everything", r, http.StatusUnprocessableEntity, "validation_failed"); !strings.Contains(r.body, `"reader.access_key_id"`) {
				t.Errorf("the answer does not name the field: %s", r.body)
			}
		})
		p := s.register(s.home)
		told(t, "with two keys", p.test(), "tested", "passed", "")
		p.owner.must(http.MethodPost, p.at+"/credentials", object{"identity": "reader", "key": keyOf(p.maintenance), "bypass_denied": true})
		told(t, "with the key of maintenance for the reader", p.test(), "test_failed", "failed", "reader_can_write")
	})

	t.Run("storage-can-delete-versions", func(t *testing.T) {
		t.Parallel()
		everything := s3test.Rights{Writes: true, Deletes: true, DeletesVersions: true}
		for name, c := range map[string]struct {
			kind                s3test.Kind
			reader, maintenance s3test.Rights
			problem             string
			readerIs, is        string
		}{
			"1 maintenance can":                {s3test.Kind{}, s3test.Reader, everything, "can_delete_versions", "untested", "failed versions=true"},
			"1 the reader can":                 {s3test.Kind{}, s3test.Rights{DeletesVersions: true}, s3test.Maintenance, "can_delete_versions", "failed versions=true", "untested"},
			"2 the bucket locks each object":   {s3test.Kind{Locks: true}, s3test.Reader, everything, "locked", "untested", "untested"},
			"3 denied":                         {s3test.Kind{}, s3test.Reader, s3test.Maintenance, "", "current write=false delete=false versions=false", "current write=true delete=true versions=false"},
			"4 the storage is silent":          {s3test.Kind{SilentAboutLocks: true}, s3test.Reader, everything, "lock_unknown", "untested", "untested"},
			"5 the storage keeps no versions":  {s3test.Kind{WithoutVersions: true}, s3test.Reader, everything, "no_versions", "untested", "untested"},
			"5 and nobody can delete versions": {s3test.Kind{WithoutVersions: true}, s3test.Reader, s3test.Maintenance, "no_versions", "untested", "untested"},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				s := populate(t)
				s.store.Become(c.kind)
				p := s.registerWith(s.home, c.reader, c.maintenance)
				got := p.test()
				if c.problem == "" {
					told(t, name, got, "tested", "passed", "")
				} else {
					told(t, name, got, "test_failed", "failed", c.problem)
				}
				if reader, maintenance := p.facts("reader"), p.facts("maintenance"); reader != c.readerIs || maintenance != c.is {
					t.Errorf("the reader is %q and maintenance %q, want %q and %q", reader, maintenance, c.readerIs, c.is)
				}
				p.neverUsable(name)
			})
		}
	})

	t.Run("storage-timeout-is-not-refusal", func(t *testing.T) {
		t.Parallel()
		hang := func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }
		for name, c := range map[string]struct {
			answer  http.HandlerFunc
			problem string
		}{
			"a time-out":                           {hang, "no_answer"},
			"a lost connection":                    {s3test.Vanish, "no_answer"},
			"an error of the server":               {s3test.Fail(http.StatusInternalServerError, "InternalError", "Access Denied"), "no_answer"},
			"an error that says denied":            {s3test.Fail(http.StatusServiceUnavailable, "AccessDenied", "Access Denied."), "no_answer"},
			"a redirect":                           {s3test.Fail(http.StatusTemporaryRedirect, "TemporaryRedirect", ""), "no_answer"},
			"another refusal":                      {s3test.Fail(http.StatusForbidden, "SignatureDoesNotMatch", "Access Denied."), "refusal_unclear"},
			"a key that is unknown":                {s3test.Fail(http.StatusForbidden, "InvalidAccessKeyId", ""), "refusal_unclear"},
			"a refusal without a reason":           {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, "refusal_unclear"},
			"denied with another status":           {s3test.Fail(http.StatusBadRequest, "AccessDenied", "Access Denied."), "refusal_unclear"},
			"an object that is not there":          {s3test.Fail(http.StatusNotFound, "NoSuchKey", ""), "refusal_unclear"},
			"an error in an answer that says done": {s3test.Fail(http.StatusOK, "AccessDenied", ""), "no_answer"},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				s := populate(t)
				for number := firstRefusal; number < firstRefusal+4; number++ {
					p := s.register(s.organization())
					s.store.At(number, func() http.HandlerFunc { return c.answer })
					told(t, name+" at request "+strconv.Itoa(number), p.test(), "test_failed", "failed", c.problem)
					s.store.Before(nil)
					if seen := p.seen(); len(seen) != number {
						t.Errorf("%s at request %d: the storage got %d requests", name, number, len(seen))
					}
					p.expect(name, "maintenance untested", "reader untested")
					if name == "a time-out" {
						break
					}
				}
			})
		}
	})

	t.Run("storage-test-interrupted", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		p := s.register(s.home)
		reached, release := s.store.Hold(t, 7)
		p.unattended = true
		if r := p.order(); r.StatusCode != http.StatusAccepted {
			t.Fatalf("order = %d %s", r.StatusCode, r.body)
		}
		await(t, reached)
		s.stop()
		release()
		s.store.Before(nil)

		again := bare(t, launch(t, s.db, configure(t, s.db.application.String()), s.Network()))
		again.outside, p.scene, p.owner.scene = s.outside, again, again
		got := p.now()
		told(t, "after the interruption", got, "not_tested", "stopped", "interrupted")
		p.expect("after the interruption", "maintenance untested", "reader untested")
		if left, want := left(got), []string{"version named", "unfinished_upload named", "version unknown"}; !slices.Equal(left, want) {
			t.Errorf("what is left is %q, want %q", left, want)
		}
		next := p.test()
		told(t, "the next test", next, "tested", "passed", "")
		if next.LastTest.Object == got.LastTest.Object {
			t.Errorf("the next test takes the same name %s", next.LastTest.Object)
		}
		if ids := s.store.Kept("/" + p.bucket + "/" + next.LastTest.Object); len(next.LastTest.Left) != 3 || len(ids) != 3 {
			t.Errorf("a passed test leaves %v and names %v", ids, next.LastTest.Left)
		} else {
			for i, one := range next.LastTest.Left {
				if one.ID == nil || *one.ID != ids[i] || one.Kind != []string{"version", "version", "delete_marker"}[i] {
					t.Errorf("a passed test leaves %v and names %+v", ids, one)
				}
			}
		}
	})

	t.Run("storage-foreign-credential", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		theirs := s.register(s.other)
		told(t, "in its own organization", theirs.test(), "tested", "passed", "")
		id := theirs.now().Maintenance.ID
		if !s.opens(id, s.other.id) {
			t.Error("its own organization cannot open the credential")
		}
		if s.opens(id, s.home.id) || s.opens(id, unknownID) || s.opens(unknownID, s.other.id) {
			t.Error("another organization opens the credential")
		}
		before := len(s.store.Seen())
		owner := s.person(s.home, authz.RoleOwner)
		at := "/api/v1/orgs/" + s.home.slug + "/storages/"
		for name, call := range map[string]func(id string) answer{
			"show":        func(id string) answer { return owner.call(http.MethodGet, at+id, nil) },
			"credentials": func(id string) answer { return owner.call(http.MethodGet, at+id+"/credentials", nil) },
			"test":        func(id string) answer { return owner.call(http.MethodPost, at+id+"/tests", nil) },
			"tests":       func(id string) answer { return owner.call(http.MethodGet, at+id+"/tests", nil) },
			"remove":      func(id string) answer { return owner.call(http.MethodDelete, at+id, nil) },
		} {
			for _, id := range []string{theirs.id, id} {
				s.sameAsUnknown(name, func() answer { return call(id) }, func() answer { return call(unknownID) })
			}
		}
		if listed := read[struct{ Data []storages.Storage }](t, owner.must(http.MethodGet, strings.TrimSuffix(at, "/"), nil)); len(listed.Data) != 0 {
			t.Errorf("the list has %d storages of another organization", len(listed.Data))
		}
		if after := len(s.store.Seen()); after != before {
			t.Errorf("the storage got %d requests", after-before)
		}
	})
}
