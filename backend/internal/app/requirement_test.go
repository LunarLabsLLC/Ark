package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

func TestTwoStepSignInForEveryone(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		shared := s.organization()
		s.run(`DELETE FROM memberships WHERE organization_id = $1`, shared.id)
		org := "/api/v1/orgs/" + shared.slug
		owner, admin, viewer := s.person(shared, authz.RoleOwner), s.person(shared, "admin"), s.person(shared, "viewer")
		project := s.value(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'one', 'One') RETURNING id::text`, shared.id)
		require := func(b *browser, on bool) answer {
			return b.call(http.MethodPut, org+"/two-step", object{"required": on})
		}
		by := func(b *browser, action, reason string) event {
			e := event{Action: action, Result: "done", OrganizationID: shared.id, ActorID: b.userID, TargetType: "organization", TargetID: shared.id}
			if reason != "" {
				e.Result, e.Reason, e.TargetType, e.TargetID = "refused", reason, "org", ""
			}
			return e
		}
		const change = "organization.two_step_change"
		told := func(when string, b *browser, required bool, rights int) {
			t.Helper()
			found := read[struct{ Data []tenancy.Organization }](t, b.must(http.MethodGet, "/api/v1/orgs", nil)).Data
			if len(found) != 1 || found[0].TwoStepRequired != required || (len(found[0].Permissions) > 0) != (rights > 0) {
				t.Errorf("%s: the own organizations are %+v", when, found)
			}
		}
		isShutOut := func(when string, b *browser) {
			t.Helper()
			for _, path := range []string{"", "/members", "/projects", "/projects/one", "/projects/" + project, "/projects/nothing"} {
				refused(t, when+": "+path, b.call(http.MethodGet, org+path, nil), http.StatusForbidden, "two_step_required")
			}
		}

		for _, without := range []*browser{owner, admin} {
			s.unchanged("a requirement that shuts out an administrator", func() {
				r := require(owner, true)
				refused(t, "a requirement that shuts out an administrator", r, http.StatusConflict, "administrator_without_two_step")
				s.writes("a requirement that shuts out an administrator", r, by(owner, change, "administrator_without_two_step"))
			})
			if without == owner {
				owner.addsPasskey()
			}
		}
		admin.addApp()

		r, _ := s.duringALock("organizations", shared.id, func() answer { return require(owner, true) }, func(tx pgx.Tx) {
			if _, err := tx.Exec(t.Context(), `UPDATE memberships SET role_id = $2 WHERE user_id = $1`, viewer.userID, s.roleID("admin")); err != nil {
				t.Fatal(err)
			}
		})
		refused(t, "a requirement while somebody becomes an administrator", r, http.StatusConflict, "administrator_without_two_step")
		s.give(shared, viewer.userID, s.roleID("viewer"))

		r = require(owner, true)
		if r.StatusCode != http.StatusOK || !read[tenancy.Organization](t, r).TwoStepRequired {
			t.Fatalf("a requirement that nobody stands against = %d %s", r.StatusCode, r.body)
		}
		s.writes("a requirement", r, by(owner, change, ""))
		if details := s.value(`SELECT details::text FROM audit_events WHERE request_id = $1`, r.Header.Get("X-Request-Id")); details != `{"required": true, "members_without": 1}` {
			t.Errorf("the event of a requirement says %s", details)
		}

		told("somebody with two steps", owner, true, 1)
		told("somebody without two steps", viewer, true, 0)
		isShutOut("somebody without two steps", viewer)
		own, theirs := s.browser(), s.browser()
		_, own.key = s.apiKey(viewer.userID, shared, authz.Scopes)
		_, theirs.key = s.apiKey(owner.userID, shared, authz.Scopes)
		isShutOut("a key of somebody without two steps", own)
		_, robot := s.machine(shared, s.roleID("viewer"))
		for name, b := range map[string]*browser{"somebody with an app": admin, "a key of somebody with a passkey": theirs, "a service account": robot} {
			if r := b.call(http.MethodGet, org+"/projects/one", nil); r.StatusCode != http.StatusOK {
				t.Errorf("%s = %d %s", name, r.StatusCode, r.body)
			}
		}
		refused(t, "an outsider", s.person(s.other, authz.RoleOwner).call(http.MethodGet, org, nil), http.StatusNotFound, "not_found")
		s.unchanged("leaving without two steps", func() {
			r := viewer.call(http.MethodDelete, org+"/membership", nil)
			refused(t, "leaving without two steps", r, http.StatusForbidden, "two_step_required")
			s.writes("leaving without two steps", r, by(viewer, "member.leave", "two_step_required"))
		})

		viewer.addApp()
		told("somebody who has added an app", viewer, true, 1)
		viewer.must(http.MethodGet, org, nil)
		viewer.must(http.MethodDelete, "/api/v1/me/authenticator-app", nil)
		isShutOut("somebody who has removed the app", viewer)
		admin.must(http.MethodDelete, "/api/v1/me/authenticator-app", nil)
		refused(t, "ending the requirement without two steps", require(admin, false), http.StatusForbidden, "two_step_required")
		refused(t, "taking the role of an administrator who is shut out", owner.call(http.MethodPatch, org+"/members/"+admin.userID, object{"role_id": s.roleID("viewer")}),
			http.StatusForbidden, "administrator_stays")

		r = require(owner, false)
		if r.StatusCode != http.StatusOK || read[tenancy.Organization](t, r).TwoStepRequired {
			t.Errorf("the end of the requirement = %d %s", r.StatusCode, r.body)
		}
		s.writes("the end of the requirement", r, by(owner, change, ""))
		told("after the end of the requirement", viewer, false, 1)
		viewer.must(http.MethodGet, org, nil)

		creator := s.person(shared, "viewer")
		s.give(shared, creator.userID, s.role(shared, authz.OrgRead, authz.ProjectCreate))
		r, before := s.duringALock("organizations", shared.id, func() answer {
			return creator.call(http.MethodPost, org+"/projects", object{"slug": "two", "name": "Two", "description": ""})
		}, func(tx pgx.Tx) {
			if _, err := tx.Exec(t.Context(), `UPDATE organizations SET two_step_required = true WHERE id = $1`, shared.id); err != nil {
				t.Fatal(err)
			}
		})
		refused(t, "a change that waits while the requirement begins", r, http.StatusForbidden, "two_step_required")
		s.writes("a change that waits while the requirement begins", r, by(creator, "project.create", "two_step_required"))
		s.stillIs("a change that waits while the requirement begins", before)
	})(t)
}

func TestARequirementAndEachKindOfAdministrator(t *testing.T) {
	t.Parallel()
	s := populate(t)
	shared := s.organization()
	s.run(`DELETE FROM memberships WHERE organization_id = $1`, shared.id)
	owner := s.person(shared, authz.RoleOwner)
	owner.addsPasskey()
	require := func() answer {
		return owner.call(http.MethodPut, "/api/v1/orgs/"+shared.slug+"/two-step", object{"required": true})
	}
	for _, only := range []authz.Permission{authz.MemberManage, authz.RoleManage} {
		name := "a requirement that shuts out somebody with " + string(only) + " alone"
		administrator := s.person(shared, "viewer")
		s.give(shared, administrator.userID, s.role(shared, only))
		s.unchanged(name, func() {
			refused(t, name, require(), http.StatusConflict, "administrator_without_two_step")
		})
		s.give(shared, administrator.userID, s.roleID("viewer"))
	}
	if r := require(); r.StatusCode != http.StatusOK {
		t.Errorf("a requirement without another administrator = %d %s", r.StatusCode, r.body)
	}
}

func TestARequirementAndANewAdministratorAtOnce(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		for range 5 {
			shared := s.organization()
			s.run(`DELETE FROM memberships WHERE organization_id = $1`, shared.id)
			owner, member := s.person(shared, authz.RoleOwner), s.person(shared, "viewer")
			owner.addsPasskey()
			org, tab := "/api/v1/orgs/"+shared.slug, *owner
			got := s.together(
				func() answer { return owner.call(http.MethodPut, org+"/two-step", object{"required": true}) },
				func() answer {
					return tab.call(http.MethodPatch, org+"/members/"+member.userID, object{"role_id": s.roleID("admin")})
				},
			)
			required := s.value(`SELECT two_step_required::text FROM organizations WHERE id = $1`, shared.id)
			if want := map[string][]int{"true": {http.StatusOK, http.StatusOK}, "false": {http.StatusOK, http.StatusConflict}}[required]; !slices.Equal(got, want) {
				t.Errorf("a requirement and a new administrator at once: %v, and it is required: %s", got, required)
			}
			written := s.value(`SELECT string_agg(action || ' ' || coalesce(reason, result), ', ' ORDER BY action) FROM audit_events WHERE organization_id = $1`, shared.id)
			if want := map[string]string{"true": "done", "false": "administrator_without_two_step"}[required]; written != strings.Join([]string{"member.update done", "organization.two_step_change " + want}, ", ") {
				t.Errorf("a requirement and a new administrator at once write %q", written)
			}
		}
	})(t)
}
