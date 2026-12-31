package app_test

import (
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
)

func refusal(t *testing.T, r answer) string {
	t.Helper()
	problem := read[struct{ Code, Detail string }](t, r)
	return strconv.Itoa(r.StatusCode) + " " + problem.Code + ": " + problem.Detail
}

func parameters(route router.Route) []string {
	var names []string
	for _, parameter := range pathParameter.FindAllString(route.Path, -1) {
		if name := strings.Trim(parameter, "{}"); name != "org" {
			names = append(names, name)
		}
	}
	return names
}

func (s *scene) sameAsUnknown(name string, foreign, unknown func() answer) {
	s.t.Helper()
	s.unchanged(name, func() {
		theirs, none := refusal(s.t, foreign()), refusal(s.t, unknown())
		if theirs != none || !strings.HasPrefix(theirs, "404 ") {
			s.t.Errorf("%s = %s, but something that does not exist = %s", name, theirs, none)
		}
	})
}

func (s *scene) tryForeignOrganization(route router.Route) {
	s.t.Helper()
	outsider, target := s.person(s.other, authz.RoleOwner), s.visitor(route, authz.RoleOwner).ready(route)
	try := func(name string, b *browser) {
		s.t.Helper()
		in := func(org string) func() answer {
			return func() answer {
				return b.call(route.Method, strings.Replace(target.at, target.org.slug, org, 1), target.sent)
			}
		}
		for _, org := range []string{target.org.slug, target.org.id} {
			s.sameAsUnknown(route.Pattern()+name, in(org), in(unknownID))
		}
	}
	try(" of another organization", outsider)
	if !route.Changes() {
		program := s.browser()
		_, program.key = s.apiKey(outsider.userID, s.other, authz.Scopes)
		try(" of another organization with a key", program)
	}
}

func (s *scene) tryForeignObjects(route router.Route, theirs map[string]string) {
	s.t.Helper()
	own := s.visitorIn(s.other, route, s.person(s.other, authz.RoleOwner))
	target, foreign := own.ready(route), s.visitor(route, authz.RoleOwner)
	foreign.body(route)
	for _, parameter := range parameters(route) {
		if parameter == "provider" {
			continue
		}
		with := func(id string) func() answer {
			at := strings.Replace(target.at, own.values[parameter], id, 1)
			return func() answer { return own.call(route.Method, at, target.sent) }
		}
		s.sameAsUnknown(route.Pattern()+" with a foreign "+parameter, with(foreign.values[parameter]), with(unknownID))
	}
	body, _ := target.sent.(object)
	for field := range body {
		with := func(value func(id string) any, id string) func() answer {
			changed := maps.Clone(body)
			changed[field] = value(id)
			return func() answer { return own.call(route.Method, target.at, changed) }
		}
		if kind, found := strings.CutSuffix(field, "_id"); found {
			plain := func(id string) any { return id }
			s.sameAsUnknown(route.Pattern()+" with a foreign "+field, with(plain, theirs[kind]), with(plain, unknownID))
		}
		if field == "holder" {
			for kind, id := range map[string]string{"team": theirs["team"], "member": theirs["user"], "service_account": theirs["service_account"]} {
				holder := func(id string) any { return object{"type": kind, "id": id} }
				s.sameAsUnknown(route.Pattern()+" with a foreign "+kind, with(holder, id), with(holder, unknownID))
			}
		}
	}
}

const (
	projectAdmin = "project-admin"
	nobody       = "nobody"
)

var callers = []string{authz.RoleOwner, "admin", "operator", "viewer", "project-member", projectAdmin, stranger, instanceAdmin, nobody}

const everyAnswer = `
GET /healthz 200
GET /readyz 200
GET /api/v1/openapi.yaml 200
GET /{path...} 200
GET /api/v1/auth/config 200
POST /api/v1/setup 200
POST /api/v1/auth/sign-in 200
POST /api/v1/auth/invitations/preview 200
POST /api/v1/auth/invitations/register 200
POST /api/v1/auth/passkey/challenge 200
POST /api/v1/auth/providers/{provider}/start 200
GET /api/v1/auth/providers/{provider}/callback 303
GET /api/v1/auth/attempt 200
DELETE /api/v1/auth/attempt 204
POST /api/v1/auth/attempt/register 200
POST /api/v1/auth/attempt/code 200
POST /api/v1/auth/attempt/passkey 200
POST /api/v1/auth/attempt/passkey/challenge 200

POST /api/v1/auth/sign-out 204 401
GET /api/v1/orgs 200 401
POST /api/v1/invitations/accept 204 401
GET /api/v1/me 200 401
PATCH /api/v1/me 200 401
PUT /api/v1/me/password 204 401
GET /api/v1/me/sessions 200 401
DELETE /api/v1/me/sessions 204 401
DELETE /api/v1/me/sessions/{session} 204 401
GET /api/v1/me/sign-in-methods 200 401
POST /api/v1/me/providers/{provider}/connect 200 401
DELETE /api/v1/me/providers/{provider} 204 401
POST /api/v1/me/authenticator-app 200 401
POST /api/v1/me/authenticator-app/confirm 200 401
DELETE /api/v1/me/authenticator-app 204 401
POST /api/v1/me/passkeys/challenge 200 401
POST /api/v1/me/passkeys 201 401
PATCH /api/v1/me/passkeys/{passkey} 204 401
DELETE /api/v1/me/passkeys/{passkey} 204 401
POST /api/v1/me/recovery-codes 200 401

GET /api/v1/admin/organizations 200 404 401
POST /api/v1/admin/organizations 201 404 401
GET /api/v1/admin/users 200 404 401
GET /api/v1/admin/sign-in-providers 200 404 401
POST /api/v1/admin/sign-in-providers 201 404 401
PATCH /api/v1/admin/sign-in-providers/{provider} 200 404 401
DELETE /api/v1/admin/sign-in-providers/{provider} 204 404 401
POST /api/v1/admin/sign-in-providers/{provider}/test 204 404 401
GET /api/v1/admin/system 200 404 401
GET /api/v1/admin/audit-events 200 404 401

GET /api/v1/orgs/{org} 200 200 200 200 200 200 404 404 401
PATCH /api/v1/orgs/{org} 200 200 403 403 403 403 404 404 401
PUT /api/v1/orgs/{org}/two-step 200 200 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/membership 204 204 204 204 204 204 404 404 401
GET /api/v1/orgs/{org}/audit-events 200 200 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/roles 200 200 200 200 403 403 404 404 401
POST /api/v1/orgs/{org}/roles 201 201 403 403 403 403 404 404 401
PUT /api/v1/orgs/{org}/roles/{role} 200 200 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/roles/{role} 204 204 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/members 200 200 200 200 403 403 404 404 401
PATCH /api/v1/orgs/{org}/members/{member} 200 200 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/members/{member} 204 204 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/invitations 200 200 403 403 403 403 404 404 401
POST /api/v1/orgs/{org}/invitations 201 201 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/invitations/{invitation} 204 204 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/teams 200 200 200 200 403 403 404 404 401
POST /api/v1/orgs/{org}/teams 201 201 403 403 403 403 404 404 401
PATCH /api/v1/orgs/{org}/teams/{team} 200 200 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/teams/{team} 204 204 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/teams/{team}/members 200 200 200 200 403 403 404 404 401
POST /api/v1/orgs/{org}/teams/{team}/members 204 204 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/teams/{team}/members/{member} 204 204 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/projects 200 200 200 200 200 200 404 404 401
POST /api/v1/orgs/{org}/projects 201 201 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/projects/{project} 200 200 200 200 404 200 404 404 401
PATCH /api/v1/orgs/{org}/projects/{project} 200 200 403 403 404 200 404 404 401
DELETE /api/v1/orgs/{org}/projects/{project} 204 204 403 403 404 204 404 404 401
GET /api/v1/orgs/{org}/projects/{project}/access 200 200 403 403 404 200 404 404 401
PUT /api/v1/orgs/{org}/projects/{project}/access 200 200 403 403 404 200 404 404 401
DELETE /api/v1/orgs/{org}/projects/{project}/access/{access} 204 204 403 403 404 204 404 404 401
GET /api/v1/orgs/{org}/projects/{project}/agents 200 200 200 200 404 200 404 404 401
POST /api/v1/orgs/{org}/projects/{project}/agents 201 201 201 403 404 201 404 404 401
GET /api/v1/orgs/{org}/projects/{project}/agents/{agent} 200 200 200 200 404 200 404 404 401
POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/enrollments 201 201 201 403 404 201 404 404 401
POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/confirmation 200 200 200 403 404 200 404 404 401
POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/revocation 200 200 200 403 404 200 404 404 401
POST /api/v1/orgs/{org}/projects/{project}/agents/{agent}/inventory-scans 202 202 202 403 404 202 404 404 401
GET /api/v1/orgs/{org}/projects/{project}/agents/{agent}/orders 200 200 200 200 404 200 404 404 401
GET /api/v1/orgs/{org}/storages 200 200 200 200 403 403 404 404 401
POST /api/v1/orgs/{org}/storages 201 201 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/bucket-check 200 200 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/storages/{storage} 200 200 200 200 403 403 404 404 401
PATCH /api/v1/orgs/{org}/storages/{storage} 200 200 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/storages/{storage} 204 204 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/storages/{storage}/credentials 200 200 403 403 403 403 404 404 401
POST /api/v1/orgs/{org}/storages/{storage}/credentials 201 201 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/storages/{storage}/tests 200 200 200 200 403 403 404 404 401
POST /api/v1/orgs/{org}/storages/{storage}/tests 202 202 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/recovery-kit 200 200 403 403 403 403 404 404 401
POST /api/v1/orgs/{org}/recovery-kit 201 403 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/recovery-kit 204 403 403 403 403 403 404 404 401
POST /api/v1/orgs/{org}/recovery-kit/acceptance 200 403 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/recovery-inventory 200 403 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/repositories 200 200 200 200 403 403 404 404 401
POST /api/v1/orgs/{org}/repositories 202 202 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/repositories/{repository} 200 200 200 200 403 403 404 404 401
POST /api/v1/orgs/{org}/repositories/{repository}/key-checks 202 202 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/jobs 200 200 200 200 403 403 404 404 401
GET /api/v1/orgs/{org}/jobs/{job} 200 200 200 200 403 403 404 404 401
GET /api/v1/orgs/{org}/service-accounts 200 200 200 200 403 403 404 404 401
POST /api/v1/orgs/{org}/service-accounts 201 201 403 403 403 403 404 404 401
PUT /api/v1/orgs/{org}/service-accounts/{service_account} 200 200 403 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/service-accounts/{service_account} 204 204 403 403 403 403 404 404 401
POST /api/v1/orgs/{org}/service-accounts/{service_account}/api-keys 201 201 403 403 403 403 404 404 401
GET /api/v1/orgs/{org}/api-keys 200 200 200 403 403 403 404 404 401
POST /api/v1/orgs/{org}/api-keys 201 201 201 403 403 403 404 404 401
DELETE /api/v1/orgs/{org}/api-keys/{api_key} 204 204 204 204 204 204 404 404 401
`

func written(t *testing.T) map[string]map[string]string {
	t.Helper()
	table := map[string]map[string]string{}
	for line := range strings.Lines(everyAnswer) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		given, row := fields[2:], map[string]string{}
		for i, caller := range callers {
			switch {
			case len(given) == 1:
				row[caller] = given[0]
			case len(given) == 2 && caller != nobody, len(given) == 3 && caller == instanceAdmin:
				row[caller] = given[0]
			case len(given) == 3 && caller != nobody:
				row[caller] = given[1]
			case caller == nobody:
				row[caller] = given[len(given)-1]
			case len(given) == len(callers):
				row[caller] = given[i]
			default:
				t.Fatalf("%q does not have an answer for each caller", line)
			}
		}
		table[fields[0]+" "+fields[1]] = row
	}
	return table
}

func (s *scene) as(route router.Route, caller string) prepared {
	s.t.Helper()
	if route.Access < router.SignedIn {
		return s.visitor(route, caller).ready(route)
	}
	role := caller
	switch caller {
	case nobody:
		role = authz.RoleOwner
	case projectAdmin:
		role = "project-member"
	}
	v := s.visitorIn(s.home, route, s.person(s.home, role))
	ready := v.ready(route)
	if project := v.values["project"]; caller == projectAdmin && project != "" {
		s.allow(project, "admin", "user_id", v.userID)
	}
	if caller == nobody {
		v.session = ""
	}
	return ready
}

func (s *scene) allow(project, role, column, holder string) {
	s.t.Helper()
	s.run(`INSERT INTO project_access (organization_id, project_id, role_id, `+column+`) SELECT organization_id, id, $2, $3 FROM projects WHERE id = $1`, project, s.roleID(role), holder)
}

func TestA1Rights(t *testing.T) {
	t.Run("authz-every-route-as-outsider", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		theirs := s.visitor(router.Route{Path: "/{role}/{member}/{team}/{project}/{agent}/{service_account}/{storage}/{repository}/{job}", Access: router.Member}, authz.RoleOwner).values
		theirs["user"] = theirs["member"]
		for _, route := range s.app.API.Routes() {
			switch route.Access {
			case router.InstanceAdministrator:
				owner := s.visitorIn(s.home, route, s.person(s.home, authz.RoleOwner))
				target := owner.ready(route)
				s.sameAsUnknown(route.Pattern(), func() answer { return target.perform() }, func() answer { return owner.call(http.MethodGet, "/api/v1/nothing", nil) })
			case router.Member:
				s.tryForeignOrganization(route)
				s.tryForeignObjects(route, theirs)
			case router.SignedIn:
				s.tryForeignObjects(route, theirs)
			}
		}
	})

	t.Run("authz-every-route-by-role", func(t *testing.T) {
		t.Parallel()
		s, table := populate(t), written(t)
		others := s.visitorIn(s.other, router.Route{Path: "/{role}/{member}/{invitation}/{team}/{project}/{agent}/{access}/{service_account}/{api_key}/{storage}/{repository}/{job}/{session}", Access: router.Member}, s.person(s.other, authz.RoleOwner))
		foreign := marks{"organization": s.other.id, "owner": others.userID}
		for name, id := range others.values {
			foreign[name] = id
		}
		for _, route := range s.app.API.Routes() {
			row, known := table[route.Pattern()]
			if !known {
				t.Errorf("the table has no row for %s", route.Pattern())
				continue
			}
			delete(table, route.Pattern())
			for _, caller := range callers {
				if route.Access < router.SignedIn && caller != nobody {
					continue
				}
				r := s.as(route, caller).perform()
				if strconv.Itoa(r.StatusCode) != row[caller] {
					t.Errorf("%s as %q = %d %s, want %s", route.Pattern(), caller, r.StatusCode, r.body, row[caller])
				}
				if route.Access != router.InstanceAdministrator {
					foreign.search(t, route.Pattern()+" as "+caller+" in another organization", r.body)
				}
			}
			s.run(`DELETE FROM identity_providers`)
		}
		for pattern := range table {
			t.Errorf("the table has a row for %s, which does not exist", pattern)
		}
	})
}

func (s *scene) role(o organization, permissions ...authz.Permission) string {
	s.t.Helper()
	name := unique("Role")
	return s.value(`INSERT INTO roles (organization_id, key, name, permissions) VALUES ($1, 'custom-' || lower($2), $2, $3) RETURNING id::text`, o.id, name, permissions)
}

func (s *scene) give(o organization, userID, roleID string) {
	s.t.Helper()
	s.run(`UPDATE memberships SET role_id = $3 WHERE organization_id = $1 AND user_id = $2`, o.id, userID, roleID)
}

func (s *scene) rights(userID string) string {
	s.t.Helper()
	return s.value(`
		SELECT coalesce(string_agg(held, ' ' ORDER BY held), '') FROM (
			SELECT unnest(r.permissions) AS held FROM memberships m JOIN roles r ON r.id = m.role_id WHERE m.user_id = $1
			UNION SELECT project_id || '/' || held FROM project_permissions, unnest(permissions) AS held WHERE actor_id = $1 AND held = ANY($2)
		) every`, userID, authz.InProject)
}

func (s *scene) duringALock(table, id string, ask func() answer, meanwhile func(tx pgx.Tx)) (got answer, before string) {
	s.t.Helper()
	return s.whileHeld(`SELECT 1 FROM `+table+` WHERE id = $1 FOR UPDATE`, id, ask, meanwhile)
}

func (s *scene) whileHeld(lock string, held any, ask func() answer, meanwhile func(tx pgx.Tx)) (got answer, before string) {
	s.t.Helper()
	tx, err := s.owner.Begin(s.t.Context())
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(s.t.Context()) }()
	if _, err := tx.Exec(s.t.Context(), lock, held); err != nil {
		s.t.Fatal(err)
	}
	answered := make(chan answer, 1)
	go func() { answered <- ask() }()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		var waiting bool
		if err := tx.QueryRow(s.t.Context(), `SELECT EXISTS (SELECT 1 FROM pg_locks WHERE NOT granted AND pg_backend_pid() = ANY (pg_blocking_pids(pid)))`).Scan(&waiting); err != nil {
			s.t.Fatal(err)
		}
		if waiting {
			break
		}
		if time.Now().After(deadline) || len(answered) > 0 {
			s.t.Fatal("the request does not wait for the lock")
		}
	}
	meanwhile(tx)
	before = s.state(tx)
	if err := tx.Commit(s.t.Context()); err != nil {
		s.t.Fatal(err)
	}
	return <-answered, before
}

func TestA3(t *testing.T) {
	t.Run("key-after-owner-lost-right", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		org := "/api/v1/orgs/" + s.home.slug
		expect := func(when string, program *browser, path string, want int) {
			t.Helper()
			if r := program.call(http.MethodGet, path, nil); r.StatusCode != want {
				t.Errorf("%s: %s = %d %s, want %d", when, path, r.StatusCode, r.body, want)
			}
		}
		holder, program := s.person(s.home, "operator"), s.browser()
		_, program.key = s.apiKey(holder.userID, s.home, authz.Scopes)
		expect("a key of an operator", program, org+"/api-keys", http.StatusOK)
		s.give(s.home, holder.userID, s.roleID("viewer"))
		expect("after another role", program, org+"/api-keys", http.StatusForbidden)
		expect("after another role", program, org, http.StatusOK)
		s.run(`DELETE FROM memberships WHERE user_id = $1`, holder.userID)
		expect("after the membership", program, org, http.StatusNotFound)

		holder, program = s.person(s.home, "project-member"), s.browser()
		_, program.key = s.apiKey(holder.userID, s.home, authz.Scopes)
		project := s.value(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'one', 'One') RETURNING id::text`, s.home.id)
		s.allow(project, "viewer", "user_id", holder.userID)
		expect("with access to the project", program, org+"/projects/one", http.StatusOK)
		s.run(`DELETE FROM project_access WHERE user_id = $1`, holder.userID)
		expect("after the access to the project", program, org+"/projects/one", http.StatusNotFound)

		machine, program := s.machine(s.home, s.roleID("operator"))
		expect("a key of a service account", program, org+"/api-keys", http.StatusOK)
		s.run(`UPDATE service_accounts SET role_id = $2 WHERE id = $1`, machine, s.roleID("viewer"))
		expect("after another role of the service account", program, org+"/api-keys", http.StatusForbidden)
		expect("after another role of the service account", program, org, http.StatusOK)
		s.run(`UPDATE service_accounts SET disabled_at = now() WHERE id = $1`, machine)
		expect("after the end of the service account", program, org, http.StatusUnauthorized)

		s.run(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'two', 'Two')`, s.home.id)
		reads, backups := s.role(s.home, authz.OrgRead, authz.ProjectRead, authz.BackupRead), s.role(s.home, authz.OrgRead, authz.BackupRead)
		holder = s.person(s.home, "viewer")
		s.give(s.home, holder.userID, reads)
		program = s.browser()
		_, program.key = s.apiKey(holder.userID, s.home, authz.Scopes)
		limited := s.browser()
		id, full := s.apiKey(holder.userID, s.home, authz.Scopes)
		limited.key = full
		s.run(`UPDATE api_keys SET project_id = $2 WHERE id = $1`, id, project)
		machine, robot := s.machine(s.home, reads)
		lists := func(when string, all, ofLimited string) {
			t.Helper()
			for name, b := range map[string]*browser{"the person": holder, "their key": program, "a service account": robot, "a key of one project": limited} {
				want := all
				if b == limited {
					want = ofLimited
				}
				if got := b.projects(s.home); got != want {
					t.Errorf("%s: %s sees the projects %q, want %q", when, name, got, want)
				}
				for _, slug := range []string{"one", "two"} {
					if r := b.call(http.MethodGet, org+"/projects/"+slug, nil); (r.StatusCode == http.StatusOK) != slices.Contains(strings.Fields(want), slug) {
						t.Errorf("%s: %s gets the project %s with %d", when, name, slug, r.StatusCode)
					}
				}
			}
		}
		lists("with project:read", "one two", "one")
		s.give(s.home, holder.userID, backups)
		s.run(`UPDATE service_accounts SET role_id = $2 WHERE id = $1`, machine, backups)
		lists("without project:read", "", "")
		for column, id := range map[string]string{"user_id": holder.userID, "service_account_id": machine} {
			s.run(`INSERT INTO project_access (organization_id, project_id, role_id, `+column+`) VALUES ($1, $2, $3, $4)`, s.home.id, project, backups, id)
		}
		lists("with another right in one project", "", "")
		s.run(`UPDATE project_access SET role_id = $1`, reads)
		lists("with project:read in one project", "one", "one")
	})

	t.Run("people-only-with-full-key", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		people := 0
		for _, route := range s.app.API.Routes() {
			if route.Access < router.SignedIn {
				continue
			}
			v := s.visitor(route, authz.RoleOwner)
			ready := v.ready(route)
			s.run(`UPDATE users SET instance_admin = true WHERE id = $1`, v.userID)
			s.run(`INSERT INTO memberships (organization_id, user_id, role_id) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, s.home.id, v.userID, s.roleID(authz.RoleOwner))
			_, v.key = s.apiKey(v.userID, s.home, authz.Scopes)
			session := v.session
			for _, held := range []string{"", session} {
				v.session = held
				if !route.Changes() && route.Access == router.Member {
					want := http.StatusForbidden
					if authz.Scopes.Has(route.Needs) {
						want = http.StatusOK
					}
					if r := ready.perform(); r.StatusCode != want {
						t.Errorf("%s with a full key = %d %s, want %d", route.Pattern(), r.StatusCode, r.body, want)
					}
					continue
				}
				people++
				s.unchanged(route.Pattern(), func() {
					refused(t, route.Pattern()+" with a full key", ready.perform(), http.StatusForbidden, "people_only")
				})
			}
		}
		if people < 80 {
			t.Errorf("only %d requests were for people", people)
		}
		machine := s.browser()
		machine.key = full(s)
		refused(t, "a key as a password", machine.call(http.MethodPost, "/api/v1/auth/sign-in", object{"email": s.operator.email, "password": machine.key}), http.StatusUnauthorized, "invalid_credentials")
		if machine.session != "" {
			t.Error("a key gives a session")
		}
	})

	t.Run("role-raises-itself", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		org := "/api/v1/orgs/" + s.home.slug
		held := []authz.Permission{
			authz.OrgRead, authz.MemberRead, authz.MemberManage, authz.RoleManage, authz.TeamManage, authz.ServiceAccountManage, authz.APIKeyCreate,
			authz.ProjectRead, authz.ProjectGrant, authz.ProjectDelete,
		}
		more := append(slices.Clone(held), authz.ContentsRelease)
		own, stronger := s.role(s.home, held...), s.role(s.home, more...)
		person := s.person(s.home, "viewer")
		s.give(s.home, person.userID, own)
		another := s.person(s.home, "viewer")
		project := s.value(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'one', 'One') RETURNING id::text`, s.home.id)
		team := s.value(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Strong') RETURNING id::text`, s.home.id)
		s.allow(project, authz.RoleOwner, "team_id", team)
		empty := s.value(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Empty') RETURNING id::text`, s.home.id)
		machine := s.value(`INSERT INTO service_accounts (organization_id, role_id, name) VALUES ($1, $2, 'Strong') RETURNING id::text`, s.home.id, stronger)
		weak := s.value(`INSERT INTO service_accounts (organization_id, role_id, name) VALUES ($1, $2, 'Weak') RETURNING id::text`, s.home.id, own)
		key := func(scopes ...authz.Permission) object {
			return object{"name": "Key", "scopes": scopes, "project_id": nil, "expires_at": soon()}
		}
		account := func(role string) object {
			return object{"name": "Machine", "description": "", "role_id": role, "disabled": false}
		}
		access := func(kind, id, role string) object {
			return object{"holder": object{"type": kind, "id": id}, "role_id": role}
		}
		before := s.rights(person.userID)
		for name, try := range map[string]struct {
			method, path string
			body         any
		}{
			"own role":                          {"PATCH", "/members/" + person.userID, object{"role_id": s.roleID(authz.RoleOwner)}},
			"own role with one more right":      {"PATCH", "/members/" + person.userID, object{"role_id": stronger}},
			"role of somebody else":             {"PATCH", "/members/" + another.userID, object{"role_id": stronger}},
			"more rights in the own role":       {"PUT", "/roles/" + own, object{"name": "Own", "description": "", "permissions": more}},
			"new role":                          {"POST", "/roles", object{"name": "New", "description": "", "permissions": more}},
			"stronger role made weaker":         {"PUT", "/roles/" + stronger, object{"name": "Weaker", "description": "", "permissions": held}},
			"team with more rights":             {"POST", "/teams/" + team + "/members", object{"user_id": person.userID}},
			"more rights for a team":            {"PUT", "/projects/one/access", access("team", empty, stronger)},
			"more rights for themselves":        {"PUT", "/projects/one/access", access("member", person.userID, stronger)},
			"more rights for a service account": {"PUT", "/projects/one/access", access("service_account", weak, stronger)},
			"a project with a stronger team":    {"DELETE", "/projects/one", nil},
			"invitation":                        {"POST", "/invitations", object{"email": "second@example.com", "role_id": stronger}},
			"new service account":               {"POST", "/service-accounts", account(stronger)},
			"other service account":             {"PUT", "/service-accounts/" + weak, account(stronger)},
			"key of a stronger service account": {"POST", "/service-accounts/" + machine + "/api-keys", key(authz.OrgRead)},
			"key with a scope they do not have": {"POST", "/api-keys", key(authz.OrgRead, authz.AuditRead)},
			"key of a service account with it":  {"POST", "/service-accounts/" + weak + "/api-keys", key(authz.OrgRead, authz.AuditRead)},
		} {
			s.unchanged(name, func() {
				refused(t, name, person.call(try.method, org+try.path, try.body), http.StatusForbidden, "role_exceeds_your_own")
			})
		}
		if after := s.rights(person.userID); after != before {
			t.Errorf("the rights were %s and are %s", before, after)
		}
		person.must(http.MethodPost, org+"/invitations", object{"email": "second@example.com", "role_id": own})
		person.must(http.MethodPost, org+"/api-keys", key(authz.OrgRead))
	})

	t.Run("last-owner", underEveryIsolation(func(t *testing.T, s *scene) {
		alone := s.organization()
		owner := s.person(alone, authz.RoleOwner)
		s.run(`DELETE FROM memberships WHERE organization_id = $1 AND user_id <> $2`, alone.id, owner.userID)
		org := "/api/v1/orgs/" + alone.slug
		administrator := s.person(alone, "admin")
		s.unchanged("the last owner", func() {
			refused(t, "leaving", owner.call(http.MethodDelete, org+"/membership", nil), http.StatusConflict, "last_owner")
			refused(t, "stepping down", owner.call(http.MethodPatch, org+"/members/"+owner.userID, object{"role_id": s.roleID("admin")}), http.StatusConflict, "last_owner")
			refused(t, "removing oneself", owner.call(http.MethodDelete, org+"/members/"+owner.userID, nil), http.StatusConflict, "last_owner")
			refused(t, "removal", administrator.call(http.MethodDelete, org+"/members/"+owner.userID, nil), http.StatusForbidden, "role_exceeds_your_own")
			refused(t, "another role", administrator.call(http.MethodPatch, org+"/members/"+owner.userID, object{"role_id": s.roleID("viewer")}), http.StatusForbidden, "role_exceeds_your_own")
		})
		leaves := func(b *browser, org string) answer { return b.call(http.MethodDelete, org+"/membership", nil) }
		stepsDown := func(b *browser, org string) answer {
			return b.call(http.MethodPatch, org+"/members/"+b.userID, object{"role_id": s.roleID("viewer")})
		}
		for round := range 10 {
			shared := s.organization()
			s.run(`DELETE FROM memberships WHERE organization_id = $1`, shared.id)
			owners := []*browser{s.person(shared, authz.RoleOwner), s.person(shared, authz.RoleOwner)}
			ways := []func(*browser, string) answer{leaves, []func(*browser, string) answer{leaves, stepsDown}[round%2]}
			answers := make([]answer, len(owners))
			s.atOnce(len(owners), func(i int) { answers[i] = ways[i](owners[i], "/api/v1/orgs/"+shared.slug) })
			statuses := []int{answers[0].StatusCode, answers[1].StatusCode}
			if slices.Sort(statuses); statuses[0] >= 300 || statuses[1] != http.StatusConflict {
				t.Errorf("two owners at once: %v", statuses)
			}
			if left := s.value(`SELECT count(*)::text FROM memberships m JOIN roles r ON r.id = m.role_id WHERE m.organization_id = $1 AND r.key = 'owner'`, shared.id); left != "1" {
				t.Errorf("%s owners are left", left)
			}
		}
	}))

	t.Run("authority-lost-while-waiting", underEveryIsolation(func(t *testing.T, s *scene) {
		tried := 0
		for _, route := range s.app.API.Routes() {
			if route.Access != router.Member || !route.Changes() {
				continue
			}
			for lost, want := range map[string]struct {
				statement string
				status    int
				code      string
			}{
				"right":          {`UPDATE memberships SET role_id = (SELECT id FROM roles WHERE key = 'project-member') WHERE user_id = $1`, http.StatusForbidden, "permission_denied"},
				"membership":     {`DELETE FROM memberships WHERE user_id = $1`, http.StatusNotFound, "not_found"},
				"session":        {`DELETE FROM sessions WHERE user_id = $1`, http.StatusUnauthorized, "unauthenticated"},
				"end of session": {`UPDATE sessions SET expires_at = now() WHERE user_id = $1`, http.StatusUnauthorized, "unauthenticated"},
			} {
				if lost == "right" && route.Needs == authz.OrgRead {
					continue
				}
				if lost == "right" && strings.Contains(route.Path, "{project}") {
					want.status, want.code = http.StatusNotFound, "not_found"
				}
				tried++
				ready := s.visitor(route, authz.RoleOwner).ready(route)
				got, before := s.duringALock("organizations", ready.org.id, func() answer { return ready.perform() }, func(tx pgx.Tx) {
					if _, err := tx.Exec(t.Context(), want.statement, ready.userID); err != nil {
						t.Fatal(err)
					}
				})
				name := route.Pattern() + " after the loss of the " + lost
				refused(t, name, got, want.status, want.code)
				s.stillIs(name, before)
			}
		}
		if tried < 80 {
			t.Errorf("only %d losses were tried", tried)
		}
	}))

	t.Run("administrator-stays", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		org := "/api/v1/orgs/" + s.home.slug
		owner := s.person(s.home, authz.RoleOwner)
		weaker, viewer := s.role(s.home, authz.OrgRead, authz.ProjectRead), s.roleID("viewer")
		for _, administers := range []authz.Permission{authz.MemberManage, authz.RoleManage} {
			role := s.role(s.home, authz.OrgRead, authz.AuditRead, administers)
			another := s.person(s.home, "viewer")
			s.give(s.home, another.userID, role)
			less, mixed := s.role(s.home, authz.OrgRead, administers), s.role(s.home, authz.OrgRead, administers, authz.TeamManage, authz.APIKeyRead)
			name := strings.ToLower(unique("project"))
			project := s.value(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, $2, $2) RETURNING id::text`, s.home.id, name)
			team := s.value(`INSERT INTO teams (organization_id, name) VALUES ($1, $2) RETURNING id::text`, s.home.id, unique("Team"))
			s.run(`INSERT INTO team_members (team_id, organization_id, user_id) VALUES ($1, $2, $3)`, team, s.home.id, another.userID)
			inProject := s.role(s.home, authz.OrgRead, authz.ProjectRead, authz.BackupCreate)
			s.run(`INSERT INTO project_access (organization_id, project_id, role_id, team_id) VALUES ($1, $2, $3, $4)`, s.home.id, project, inProject, team)
			s.allow(project, "viewer", "user_id", another.userID)
			ofTeam := s.value(`SELECT id::text FROM project_access WHERE team_id = $1`, team)
			ofMember := s.value(`SELECT id::text FROM project_access WHERE user_id = $1`, another.userID)
			terms := func(permissions ...authz.Permission) object {
				return object{"name": unique("Changed"), "description": "", "permissions": permissions}
			}
			access := func(kind, id, role string) object {
				return object{"holder": object{"type": kind, "id": id}, "role_id": role}
			}
			tradedInProject := s.role(s.home, authz.OrgRead, authz.ProjectRead, authz.BackupDelete)
			tries := []struct {
				method, path, pattern string
				body                  any
				status                int
				code                  string
			}{
				{"PATCH", "/members/" + another.userID, "/members/{member}", object{"role_id": viewer}, 403, "administrator_stays"},
				{"PATCH", "/members/" + another.userID, "/members/{member}", object{"role_id": less}, 403, "administrator_stays"},
				{"PATCH", "/members/" + another.userID, "/members/{member}", object{"role_id": mixed}, 403, "administrator_stays"},
				{"PUT", "/roles/" + role, "/roles/{role}", terms(authz.OrgRead, administers), 403, "administrator_stays"},
				{"PUT", "/roles/" + role, "/roles/{role}", terms(authz.OrgRead, administers, authz.TeamManage), 403, "administrator_stays"},
				{"PUT", "/roles/" + inProject, "/roles/{role}", terms(authz.OrgRead, authz.ProjectRead, authz.BackupDelete), 403, "administrator_stays"},
				{"PUT", "/projects/" + name + "/access", "/projects/{project}/access", access("team", team, tradedInProject), 403, "administrator_stays"},
				{"DELETE", "/members/" + another.userID, "/members/{member}", nil, 403, "administrator_stays"},
				{"PUT", "/roles/" + role, "/roles/{role}", terms(authz.OrgRead), 403, "administrator_stays"},
				{"PUT", "/roles/" + inProject, "/roles/{role}", terms(authz.OrgRead, authz.ProjectRead), 403, "administrator_stays"},
				{"DELETE", "/roles/" + role, "/roles/{role}", nil, 409, "role_in_use"},
				{"DELETE", "/roles/" + inProject, "/roles/{role}", nil, 409, "role_in_use"},
				{"PATCH", "/teams/" + team, "/teams/{team}", object{"name": unique("Renamed"), "description": ""}, 200, ""},
				{"DELETE", "/teams/" + team, "/teams/{team}", nil, 403, "administrator_stays"},
				{"DELETE", "/teams/" + team + "/members/" + another.userID, "/teams/{team}/members/{member}", nil, 403, "administrator_stays"},
				{"PUT", "/projects/" + name + "/access", "/projects/{project}/access", access("member", another.userID, weaker), 403, "administrator_stays"},
				{"PUT", "/projects/" + name + "/access", "/projects/{project}/access", access("team", team, weaker), 403, "administrator_stays"},
				{"DELETE", "/projects/" + name + "/access/" + ofMember, "/projects/{project}/access/{access}", nil, 403, "administrator_stays"},
				{"DELETE", "/projects/" + name + "/access/" + ofTeam, "/projects/{project}/access/{access}", nil, 403, "administrator_stays"},
				{"PATCH", "/projects/" + name, "/projects/{project}", object{"name": "Renamed", "description": ""}, 200, ""},
				{"DELETE", "/projects/" + name, "/projects/{project}", nil, 403, "administrator_stays"},
				{"PUT", "/two-step", "/two-step", object{"required": true}, 409, "administrator_without_two_step"},
			}
			covered := map[string]bool{}
			before := s.rights(another.userID)
			for _, try := range tries {
				covered[try.method+" /api/v1/orgs/{org}"+try.pattern] = true
				r := owner.call(try.method, org+try.path, try.body)
				if r.StatusCode != try.status || !strings.Contains(r.body, try.code) {
					t.Errorf("%s %s = %d %s, want %d %s", try.method, try.pattern, r.StatusCode, r.body, try.status, try.code)
				}
				if after := s.rights(another.userID); after != before {
					t.Fatalf("%s %s changed the rights of an administrator from %s to %s", try.method, try.pattern, before, after)
				}
			}
			more := s.role(s.home, authz.OrgRead, authz.AuditRead, administers, authz.TeamManage)
			secondTeam := s.value(`INSERT INTO teams (organization_id, name) VALUES ($1, $2) RETURNING id::text`, s.home.id, unique("Team"))
			s.run(`INSERT INTO project_access (organization_id, project_id, role_id, team_id) VALUES ($1, $2, $3, $4)`, s.home.id, project, s.role(s.home, authz.OrgRead, authz.RestoreNew), secondTeam)
			for _, adds := range []struct {
				method, path string
				body         any
				right        string
			}{
				{"PUT", "/roles/" + inProject, terms(authz.OrgRead, authz.ProjectRead, authz.BackupCreate, authz.ContentsRelease), project + "/" + string(authz.ContentsRelease)},
				{"PUT", "/projects/" + name + "/access", access("member", another.userID, s.role(s.home, authz.OrgRead, authz.ProjectRead, authz.BackupRead, authz.HookManage)), project + "/" + string(authz.HookManage)},
				{"POST", "/teams/" + secondTeam + "/members", object{"user_id": another.userID}, project + "/" + string(authz.RestoreNew)},
				{"PATCH", "/members/" + another.userID, object{"role_id": more}, string(authz.TeamManage)},
				{"PUT", "/roles/" + more, terms(authz.OrgRead, authz.AuditRead, administers, authz.TeamManage, authz.ProjectCreate), string(authz.ProjectCreate)},
			} {
				had := strings.Fields(s.rights(another.userID))
				r := owner.call(adds.method, org+adds.path, adds.body)
				has := strings.Fields(s.rights(another.userID))
				if r.StatusCode >= http.StatusBadRequest || slices.Contains(had, adds.right) || !slices.Contains(has, adds.right) {
					t.Errorf("only adding %s with %s %s = %d %s: %v, before %v", adds.right, adds.method, adds.path, r.StatusCode, r.body, has, had)
				}
				for _, right := range had {
					if !slices.Contains(has, right) {
						t.Errorf("adding %s took %s", adds.right, right)
					}
				}
			}
			member := s.person(s.home, "viewer")
			s.give(s.home, member.userID, s.role(s.home, authz.OrgRead, authz.AuditRead))
			owner.must(http.MethodPatch, org+"/members/"+member.userID, object{"role_id": less})
			refused(t, "what was allowed before the member was an administrator", owner.call(http.MethodPatch, org+"/members/"+member.userID, object{"role_id": viewer}), http.StatusForbidden, "administrator_stays")
			for _, route := range s.app.API.Routes() {
				takes := slices.Contains([]string{http.MethodPut, http.MethodPatch, http.MethodDelete}, route.Method)
				about := slices.ContainsFunc([]string{"{member}", "{role}", "{team}", "{project}", "/two-step"}, func(part string) bool { return strings.Contains(route.Path, part) })
				if route.Access == router.Member && takes && about && !covered[route.Pattern()] {
					t.Errorf("nobody tried %s against another administrator", route.Pattern())
				}
			}
		}
		another := s.person(s.home, "viewer")
		s.give(s.home, another.userID, s.role(s.home, authz.OrgRead, authz.MemberManage))
		reads := s.role(s.home, authz.OrgRead, authz.ProjectRead)
		s.run(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'first', 'First')`, s.home.id)
		s.run(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'second', 'Second')`, s.home.id)
		grants := map[string]string{}
		for slug, column := range map[string]string{"first": "team_id", "second": "user_id"} {
			holder := another.userID
			if column == "team_id" {
				holder = s.value(`INSERT INTO teams (organization_id, name) VALUES ($1, 'Readers') RETURNING id::text`, s.home.id)
				s.run(`INSERT INTO team_members (team_id, organization_id, user_id) VALUES ($1, $2, $3)`, holder, s.home.id, another.userID)
			}
			grants[slug] = s.value(`INSERT INTO project_access (organization_id, project_id, role_id, `+column+`) SELECT $1, id, $2, $3 FROM projects WHERE organization_id = $1 AND slug = $4 RETURNING id::text`,
				s.home.id, reads, holder, slug)
		}
		reaches := func(when, want string) {
			t.Helper()
			if got := another.projects(s.home); got != want {
				t.Errorf("%s: the other administrator reaches %q, want %q", when, got, want)
			}
		}
		reaches("with a grant in each project", "first second")
		redundant := s.value(`INSERT INTO project_access (organization_id, project_id, role_id, user_id) SELECT $1, id, $2, $3 FROM projects WHERE organization_id = $1 AND slug = 'first' RETURNING id::text`,
			s.home.id, reads, another.userID)
		refused(t, "taking one of two projects", owner.call(http.MethodDelete, org+"/projects/second/access/"+grants["second"], nil), http.StatusForbidden, "administrator_stays")
		reaches("after a refusal", "first second")
		owner.must(http.MethodDelete, org+"/projects/first/access/"+redundant, nil)
		reaches("without a grant that the team has too", "first second")
		refused(t, "taking the grant of the team", owner.call(http.MethodDelete, org+"/projects/first/access/"+grants["first"], nil), http.StatusForbidden, "administrator_stays")
		reaches("after a refusal", "first second")

		second := s.person(s.home, authz.RoleOwner)
		refused(t, "removing another owner", owner.call(http.MethodDelete, org+"/members/"+second.userID, nil), http.StatusForbidden, "administrator_stays")
		refused(t, "making another owner an admin", owner.call(http.MethodPatch, org+"/members/"+second.userID, object{"role_id": s.roleID("admin")}), http.StatusForbidden, "administrator_stays")
		second.must(http.MethodPatch, org+"/members/"+second.userID, object{"role_id": viewer})
		if left := s.rights(second.userID); strings.Contains(left, string(authz.MemberManage)) {
			t.Errorf("an owner who steps down keeps %s", left)
		}
		owner.must(http.MethodDelete, org+"/membership", nil)
		if left := s.rights(owner.userID); left != "" {
			t.Errorf("an owner who leaves keeps %s", left)
		}
		alone := s.organization()
		last := s.person(alone, authz.RoleOwner)
		s.run(`DELETE FROM memberships WHERE organization_id = $1 AND user_id <> $2`, alone.id, last.userID)
		refused(t, "the last owner steps down", last.call(http.MethodPatch, "/api/v1/orgs/"+alone.slug+"/members/"+last.userID, object{"role_id": viewer}), http.StatusConflict, "last_owner")
		refused(t, "the last owner leaves", last.call(http.MethodDelete, "/api/v1/orgs/"+alone.slug+"/membership", nil), http.StatusConflict, "last_owner")
	})
}

func TestRightsLostWhileADeletionOfAProjectWaits(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		const name = "deleting a project after the loss of project:delete alone"
		route := s.route("DELETE /api/v1/orgs/{org}/projects/{project}")
		v := s.visitor(route, authz.RoleOwner)
		reader := s.role(s.home, authz.OrgRead, authz.ProjectRead)
		r, before := s.duringALock("organizations", s.home.id, func() answer { return v.ready(route).perform() }, func(tx pgx.Tx) {
			if _, err := tx.Exec(t.Context(), `UPDATE memberships SET role_id = $2 WHERE user_id = $1`, v.userID, reader); err != nil {
				t.Fatal(err)
			}
		})
		refused(t, name, r, http.StatusForbidden, "permission_denied")
		s.writes(name, r, event{Action: "project.delete", Result: "refused", Reason: "permission_denied", OrganizationID: s.home.id, ActorID: v.userID, TargetType: "project", TargetID: v.values["project"]})
		s.stillIs(name, before)
	})(t)
}

func full(s *scene) string {
	_, key := s.apiKey(s.operator.userID, s.home, authz.Scopes)
	return key
}
