package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/access"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
)

func TestDeletingAProject(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		withAccess := s.route("DELETE /api/v1/orgs/{org}/projects/{project}/access/{access}")
		made := func() (v *visitor, id, at string) {
			v = s.visitor(withAccess, authz.RoleOwner)
			id = v.values["project"]
			return v, id, "/api/v1/orgs/" + s.home.slug + "/projects/" + id
		}
		event := func(v *visitor, id, reason string) event {
			e := event{Action: "project.delete", Result: "done", OrganizationID: s.home.id, ActorID: v.userID, TargetType: "project", TargetID: id}
			if reason != "" {
				e.Result, e.Reason = "refused", reason
			}
			return e
		}

		_, kept, _ := made()
		v, id, at := made()
		slug := s.value(`SELECT slug FROM projects WHERE id = $1`, id)
		program := s.browser()
		keyID, full := s.apiKey(v.userID, s.home, authz.Scopes)
		program.key = full
		s.run(`UPDATE api_keys SET project_id = $2 WHERE id = $1`, keyID, id)
		revoked, _ := s.apiKey(v.userID, s.home, authz.Scopes)
		s.run(`UPDATE api_keys SET project_id = $2, revoked_at = now() WHERE id = $1`, revoked, id)
		machine, robot := s.machine(s.home, s.roleID("viewer"))
		s.run(`UPDATE api_keys SET project_id = $2 WHERE service_account_id = $1`, machine, id)
		program.must(http.MethodGet, at, nil)
		given := v.must(http.MethodGet, at+"/access", nil).body
		if !strings.Contains(given, v.values["access"]) {
			t.Fatalf("the project has the accesses %s", given)
		}
		ended := s.value(`
			SELECT jsonb_build_object('slug', $1::text, 'access', $2::jsonb -> 'data', 'working_keys', jsonb_agg(
				jsonb_build_object('id', id, 'name', name) || CASE id WHEN $3 THEN jsonb_build_object('owner_type', 'user', 'owner_id', $4::text)
				ELSE jsonb_build_object('owner_type', 'service_account', 'owner_id', $5::text) END ORDER BY id <> $3))::text
			FROM api_keys WHERE id = $3 OR service_account_id = $5::uuid`, slug, given, keyID, v.userID, machine)
		s.auditFails(func() {
			s.unchanged("deleting a project without an event", func() {
				refused(t, "deleting a project without an event", v.call(http.MethodDelete, at, nil), http.StatusInternalServerError, "internal_error")
			})
		})
		r := v.call(http.MethodDelete, at, nil)
		if r.StatusCode != http.StatusNoContent {
			t.Fatalf("deleting a project = %d %s", r.StatusCode, r.body)
		}
		s.writes("deleting a project", r, event(v, id, ""))
		if details := s.value(`SELECT details::text || project_id FROM audit_events WHERE request_id = $1`, r.Header.Get("X-Request-Id")); details != ended+id {
			t.Errorf("the event of a deleted project says %s, want %s", details, ended+id)
		}
		refused(t, "a key of a deleted project", program.call(http.MethodGet, "/api/v1/orgs/"+s.home.slug, nil), http.StatusUnauthorized, "unauthenticated")
		refused(t, "a key of a service account for a deleted project", robot.call(http.MethodGet, "/api/v1/orgs/"+s.home.slug, nil), http.StatusUnauthorized, "unauthenticated")
		refused(t, "a deleted project", v.call(http.MethodGet, at, nil), http.StatusNotFound, "not_found")
		if left := s.value(`SELECT (SELECT count(*) FROM project_access WHERE project_id = $1)::text || (SELECT count(*) FROM project_access WHERE project_id = $2)`, id, kept); left != "01" {
			t.Errorf("the accesses to the deleted and to another project are %s", left)
		}
		v.must(http.MethodPost, "/api/v1/orgs/"+s.home.slug+"/projects", object{"slug": slug, "name": "Again", "description": ""})

		v, id, at = made()
		machineAt := at + "/agents/" + read[struct{ ID string }](t, v.must(http.MethodPost, at+"/agents", object{"name": "Machine"})).ID
		stays := func(state string) {
			t.Helper()
			name := "deleting a project with a machine that is " + state
			if got := read[struct{ State string }](t, v.must(http.MethodGet, machineAt, nil)).State; got != state {
				t.Fatalf("%s: it is %s", name, got)
			}
			s.unchanged(name, func() {
				r := v.call(http.MethodDelete, at, nil)
				refused(t, name, r, http.StatusConflict, "project_has_machines")
				s.writes(name, r, event(v, id, "project_has_machines"))
			})
		}
		stays("created")
		v.must(http.MethodPost, machineAt+"/revocation", nil)
		stays("revoked")

		for range 5 {
			v, id, at := made()
			tab := v.alsoSignedIn()
			if got := s.together(
				func() answer { return v.call(http.MethodDelete, at, nil) },
				func() answer { return tab.call(http.MethodDelete, at, nil) },
			); !slices.Equal(got, []int{http.StatusNoContent, http.StatusNotFound}) {
				t.Errorf("deleting a project twice at once: %v", got)
			}
			if written := s.value(`SELECT string_agg(coalesce(reason, result), ' ' ORDER BY result) FROM audit_events WHERE action = 'project.delete' AND target_id = $1`, id); written != "done not_found" {
				t.Errorf("deleting a project twice at once writes %q", written)
			}

			v, id, at = made()
			tab = v.alsoSignedIn()
			given := object{"holder": object{"type": "member", "id": s.person(s.home, "viewer").userID}, "role_id": s.roleID("viewer")}
			if got := s.together(
				func() answer { return v.call(http.MethodDelete, at, nil) },
				func() answer { return tab.call(http.MethodPut, at+"/access", given) },
			); !slices.Equal(got, []int{http.StatusOK, http.StatusNoContent}) && !slices.Equal(got, []int{http.StatusNoContent, http.StatusNotFound}) {
				t.Errorf("deleting a project and giving access to it at once: %v", got)
			}
			if left := s.value(`SELECT count(*)::text FROM projects WHERE id = $1`, id); left != "0" {
				t.Error("a project survives an access that was given at the same moment")
			}

			v, id, at = made()
			key := object{"name": "Key", "scopes": []string{"project:read"}, "project_id": id, "expires_at": soon()}
			tab = v.alsoSignedIn()
			if got := s.together(
				func() answer { return v.call(http.MethodDelete, at, nil) },
				func() answer { return tab.call(http.MethodPost, "/api/v1/orgs/"+s.home.slug+"/api-keys", key) },
			); !slices.Equal(got, []int{http.StatusCreated, http.StatusNoContent}) && !slices.Equal(got, []int{http.StatusNoContent, http.StatusNotFound}) {
				t.Errorf("deleting a project and making a key for it at once: %v", got)
			}
			if left := s.value(`SELECT count(*)::text FROM api_keys WHERE project_id = $1`, id); left != "0" {
				t.Errorf("%s keys of a deleted project are left", left)
			}
		}
	})(t)
}

func TestTheOwnRightsInAProject(t *testing.T) {
	t.Parallel()
	s := populate(t)
	org := "/api/v1/orgs/" + s.home.slug
	project := map[string]string{}
	for _, slug := range []string{"one", "two"} {
		project[slug] = s.value(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, $2, $2) RETURNING id::text`, s.home.id, slug)
	}
	reads := authz.Set{authz.ProjectRead, authz.BackupRead}
	operates := authz.Set{authz.ProjectRead, authz.BackupRead, authz.BackupCreate, authz.AgentManage}
	every := authz.InProject
	owner, viewer, member, both, lender := s.person(s.home, authz.RoleOwner), s.person(s.home, "viewer"), s.person(s.home, "project-member"), s.person(s.home, "viewer"), s.person(s.home, "viewer")
	s.allow(project["one"], "operator", "user_id", member.userID)
	s.give(s.home, both.userID, s.role(s.home, authz.OrgRead, authz.ProjectRead, authz.HookManage))
	team := s.value(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Team') RETURNING id::text`, s.home.id)
	s.run(`INSERT INTO team_members (team_id, organization_id, user_id) VALUES ($1, $2, $3), ($1, $2, $4)`, team, s.home.id, both.userID, lender.userID)
	s.run(`INSERT INTO project_access (organization_id, project_id, role_id, team_id) VALUES ($1, $2, $3, $4)`, s.home.id, project["one"], s.role(s.home, authz.OrgRead, authz.MemberManage, authz.BackupDelete), team)
	s.allow(project["one"], "operator", "user_id", both.userID)

	ofOwner, narrow, limited := s.browser(), s.browser(), s.browser()
	_, ofOwner.key = s.apiKey(owner.userID, s.home, authz.Scopes)
	_, narrow.key = s.apiKey(owner.userID, s.home, authz.Set{authz.ProjectRead})
	id, full := s.apiKey(owner.userID, s.home, authz.Scopes)
	limited.key = full
	s.run(`UPDATE api_keys SET project_id = $2 WHERE id = $1`, id, project["one"])
	machine, robot := s.machine(s.home, s.roleID("viewer"))
	s.allow(project["two"], "operator", "service_account_id", machine)

	for name, c := range map[string]struct {
		by       *browser
		one, two authz.Set
	}{
		"an owner":                    {owner, every, every},
		"a viewer":                    {viewer, reads, reads},
		"somebody in one project":     {member, operates, nil},
		"somebody with a team too":    {both, append(slices.Clone(operates), authz.BackupDelete, authz.HookManage), authz.Set{authz.ProjectRead, authz.HookManage}},
		"a key of an owner":           {ofOwner, authz.Set{authz.ProjectRead, authz.BackupRead, authz.BackupCreate}, authz.Set{authz.ProjectRead, authz.BackupRead, authz.BackupCreate}},
		"a key that reads projects":   {narrow, authz.Set{authz.ProjectRead}, authz.Set{authz.ProjectRead}},
		"a key of one project":        {limited, authz.Set{authz.ProjectRead, authz.BackupRead, authz.BackupCreate}, nil},
		"a service account elsewhere": {robot, reads, authz.Set{authz.ProjectRead, authz.BackupRead, authz.BackupCreate}},
	} {
		listed := map[string]authz.Set{}
		for _, p := range read[struct{ Data []access.Project }](t, c.by.must(http.MethodGet, org+"/projects", nil)).Data {
			listed[p.Slug] = p.Permissions
		}
		for slug, want := range map[string]authz.Set{"one": c.one, "two": c.two} {
			want = every.Intersect(want)
			if !slices.Equal(listed[slug], want) {
				t.Errorf("%s has %v in the list for %s, want %v", name, listed[slug], slug, want)
			}
			r := c.by.call(http.MethodGet, org+"/projects/"+slug, nil)
			if len(want) == 0 {
				refused(t, name+" in "+slug, r, http.StatusNotFound, "not_found")
			} else if got := read[access.Project](t, r).Permissions; !slices.Equal(got, want) {
				t.Errorf("%s has %v in %s, want %v", name, got, slug, want)
			}
		}
	}
	for method, r := range map[string]answer{
		"making":   owner.must(http.MethodPost, org+"/projects", object{"slug": "three", "name": "Three", "description": ""}),
		"changing": owner.must(http.MethodPatch, org+"/projects/one", object{"name": "One", "description": ""}),
	} {
		if got := read[access.Project](t, r).Permissions; !slices.Equal(got, every) {
			t.Errorf("%s a project answers with the rights %v", method, got)
		}
	}
}

func TestSessionsNameTheirBrowser(t *testing.T) {
	t.Parallel()
	s := populate(t)
	const mark = "marked-browser"
	for name, c := range map[string]struct {
		sent string
		want any
	}{
		"a browser":                     {mark + " Firefox/141.0 (X11; Linux)", mark + " Firefox/141.0 (X11; Linux)"},
		"no name":                       {"", nil},
		"a name of blanks":              {" \t ", nil},
		"control characters":            {mark + "\x1b[31m\x00\r\nred\u0085\xff", mark + "[31mred"},
		"format characters":             {mark + "\u202eder\u200b\u2028\u2029\ufeff", mark + "der"},
		"only format characters":        {"\u202e\u200b", nil},
		"a script":                      {"<script>" + mark + "</script>", "<script>" + mark + "</script>"},
		"a name that is too long":       {mark + strings.Repeat("é", 300), mark + strings.Repeat("é", 255-len(mark))},
		"a long name that ends blankly": {strings.Repeat("a", 254) + " b", strings.Repeat("a", 254)},
	} {
		person := s.person(s.home, "viewer")
		tab := s.browser()
		tab.userID = person.userID
		r := tab.call(http.MethodPost, signInPath, object{"email": person.email, "password": rightPassword}, "User-Agent: "+c.sent)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s: signing in = %d %s", name, r.StatusCode, r.body)
		}
		for _, one := range read[struct{ Data []sessions.Session }](t, tab.must(http.MethodGet, "/api/v1/me/sessions", nil)).Data {
			var got any
			if one.Browser != nil {
				got = *one.Browser
			}
			if want := map[bool]any{true: c.want, false: nil}[one.Current]; got != want {
				t.Errorf("%s: the session names the browser %q, want %q", name, got, want)
			}
		}
	}
	marks{"browser": mark}.searchLog(t, s.logs)
	marks{"browser": mark}.search(t, "the audit log", s.state(s.owner, "audit_events"))
}

func TestTheUsersOfTheInstance(t *testing.T) {
	t.Parallel()
	s := populate(t)
	provider := s.visitor(s.route(callback), "")
	invited := s.person(organization{}, stranger)
	everywhere := s.person(s.home, "viewer")
	s.run(`INSERT INTO memberships (organization_id, user_id, role_id) VALUES ($1, $2, $3)`, s.other.id, everywhere.userID, s.roleID(authz.RoleOwner))
	everywhere.addsPasskey()
	provider.connected(everywhere, provider.values["provider"])
	alone := s.person(s.home, "viewer")
	provider.connected(alone, provider.values["provider"])
	s.run(`UPDATE users SET password_hash = NULL, password_changed_at = NULL WHERE id = $1`, alone.userID)
	s.run(`DELETE FROM sessions WHERE user_id = $1`, alone.userID)
	s.run(`UPDATE sessions SET last_seen_at = '2026-01-02 03:04:05Z' WHERE user_id = $1`, everywhere.userID)
	crowded := s.person(organization{}, stranger)
	s.run(`WITH made AS (INSERT INTO organizations (slug, name, created_at) SELECT 'many-' || n, 'Many', now() + n * interval '1 second' FROM generate_series(1, 101) n RETURNING id)
		INSERT INTO memberships (organization_id, user_id, role_id) SELECT id, $1, $2 FROM made`, crowded.userID, s.roleID("viewer"))

	r := s.operator.must(http.MethodGet, "/api/v1/admin/users?limit=100", nil)
	found := map[string]account.Listed{}
	for _, one := range read[struct{ Data []account.Listed }](t, r).Data {
		found[one.ID] = one
	}
	for name, c := range map[string]struct {
		person        *browser
		methods, orgs []string
		active        string
	}{
		"nobody's member":        {invited, []string{"password"}, nil, "now"},
		"a member of two":        {everywhere, []string{"password", "provider", "passkey"}, []string{s.home.slug, s.other.slug}, "2026-01-02 03:04:05"},
		"somebody signed out":    {alone, []string{"provider"}, []string{s.home.slug}, ""},
		"the operator of itself": {s.operator, []string{"password"}, nil, "now"},
	} {
		got := found[c.person.userID]
		var slugs []string
		for _, o := range got.Organizations {
			slugs = append(slugs, o.Slug)
		}
		active := ""
		if got.LastActiveAt != nil {
			if active = got.LastActiveAt.UTC().Format("2006-01-02 15:04:05"); c.active == "now" {
				active = "now"
			}
		}
		if got.Email != c.person.email || !slices.Equal(got.SignInMethods, c.methods) || !slices.Equal(slugs, c.orgs) || got.OrganizationCount != len(c.orgs) || active != c.active {
			t.Errorf("%s is listed as %+v", name, got)
		}
	}
	if got := found[crowded.userID]; len(got.Organizations) != 100 || got.OrganizationCount != 101 || got.Organizations[0].Slug != "many-1" || got.Organizations[99].Slug != "many-100" {
		t.Errorf("somebody in 101 organizations is listed with %d of %d", len(got.Organizations), got.OrganizationCount)
	}
}

func TestWhatTheOperatorDecidedIsToldWithoutSecrets(t *testing.T) {
	t.Parallel()
	s := populate(t)
	system := s.operator.must(http.MethodGet, "/api/v1/admin/system", nil)
	if told := read[map[string]string](t, system); told["secret_key_source"] != "file" || len(told) != 4 {
		t.Errorf("the system is told as %v", told)
	}
	marks{"key": sealingKey, "path of a secret": "/secret", "setting": "ARK_"}.searchAnswer(t, "the system", system)
	s.provider()
	for _, provider := range read[struct {
		Data []struct{ Registration string }
	}](t, s.operator.must(http.MethodGet, "/api/v1/admin/sign-in-providers", nil)).Data {
		if provider.Registration != "invitation" {
			t.Errorf("a provider says that %q may register", provider.Registration)
		}
	}
}

func TestADeletedProjectWhileAChangeWaits(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		v := s.visitor(s.route("PATCH /api/v1/orgs/{org}/projects/{project}"), authz.RoleOwner)
		id := v.values["project"]
		r, before := s.duringALock("organizations", s.home.id, func() answer {
			return v.call(http.MethodPatch, "/api/v1/orgs/"+s.home.slug+"/projects/"+id, object{"name": "Late", "description": ""})
		}, func(tx pgx.Tx) {
			if _, err := tx.Exec(t.Context(), `DELETE FROM projects WHERE id = $1`, id); err != nil {
				t.Fatal(err)
			}
		})
		refused(t, "a change of a project that is deleted meanwhile", r, http.StatusNotFound, "not_found")
		s.writes("a change of a project that is deleted meanwhile", r, event{Action: "project.update", Result: "refused", Reason: "not_found", OrganizationID: s.home.id, ActorID: v.userID, TargetType: "project", TargetID: id})
		s.stillIs("a change of a project that is deleted meanwhile", before)
	})(t)
}
