package app_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
)

func TestMissingFieldsAreRefused(t *testing.T) {
	t.Parallel()
	s, tried := populate(t), 0
	for _, route := range s.app.API.Routes() {
		operation := s.operations[route.Pattern()]
		if operation == nil || operation.RequestBody == nil {
			continue
		}
		ready := s.visitor(route, authz.RoleOwner).ready(route)
		try := func(kind, field string, change func(body object)) {
			tried++
			name, body := route.Pattern()+" with a "+kind+" "+field, maps.Clone(ready.sent.(object))
			change(body)
			ready.address = s.browser().address
			s.unchanged(name, func() {
				r := ready.call(route.Method, ready.at, body)
				if route.Path == "/api/v1/setup" && field == "secret" {
					refused(t, name, r, http.StatusForbidden, "setup_refused")
				} else if refused(t, name, r, http.StatusUnprocessableEntity, "validation_failed"); !strings.Contains(r.body, `"field":"`+field+`"`) {
					t.Errorf("%s: %s does not name the field", name, r.body)
				}
			})
		}
		misspell := func(kind, field string, value any) {
			tried++
			name := route.Pattern() + " with " + field + " " + kind
			own, others := string(asRaw(t, value)), maps.Clone(ready.sent.(object))
			delete(others, field)
			rest := string(asRaw(t, others))
			rest = rest[1 : len(rest)-1]
			if rest != "" {
				rest = "," + rest
			}
			exact, upper := `"`+field+`":`+own, `"`+strings.ToUpper(field)+`":null`
			body := map[string]string{
				"in capitals": upper, "in capitals before it": upper + "," + exact, "in capitals after it": exact + "," + upper, "twice": exact + "," + exact,
			}[kind]
			ready.address = s.browser().address
			s.unchanged(name, func() {
				refused(t, name, ready.call(route.Method, ready.at, json.RawMessage("{"+body+rest+"}")), http.StatusBadRequest, "invalid_body")
			})
		}
		schema := operation.RequestBody.Value.Content["application/json"].Schema.Value
		for field, property := range schema.Properties {
			value, sent := ready.sent.(object)[field]
			if !sent {
				value = "marked"
			}
			for _, kind := range []string{"in capitals", "in capitals before it", "in capitals after it", "twice"} {
				misspell(kind, field, value)
			}
			if slices.Contains(schema.Required, field) {
				try("missing", field, func(body object) { delete(body, field) })
			}
			if property.Value.VisitJSON(nil) != nil {
				try("null", field, func(body object) { body[field] = nil })
			}
		}
		if r := ready.perform(); r.StatusCode >= http.StatusBadRequest {
			t.Errorf("%s with every field = %d %s", route.Pattern(), r.StatusCode, r.body)
		}
		s.run(`DELETE FROM identity_providers`)
	}
	if tried < 360 {
		t.Errorf("only %d fields were tried", tried)
	}
}

func asRaw(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func (s *scene) machine(o organization, role string) (id string, program *browser) {
	s.t.Helper()
	id = s.value(`INSERT INTO service_accounts (organization_id, role_id, name) VALUES ($1, $2, $3) RETURNING id::text`, o.id, role, unique("Machine"))
	key, full := s.apiKey(s.operator.userID, o, authz.Scopes)
	s.run(`UPDATE api_keys SET user_id = NULL, service_account_id = $2 WHERE id = $1`, key, id)
	program = s.browser()
	program.key = full
	return id, program
}

func TestOnlyAnExplicitFalseEnablesAServiceAccount(t *testing.T) {
	t.Parallel()
	s := populate(t)
	org := "/api/v1/orgs/" + s.home.slug
	owner := s.person(s.home, authz.RoleOwner)
	id, program := s.machine(s.home, s.roleID("viewer"))
	works := func(when string, want int) {
		t.Helper()
		if r := program.call(http.MethodGet, org, nil); r.StatusCode != want {
			t.Errorf("the key %s = %d, want %d", when, r.StatusCode, want)
		}
	}
	terms := func(change object) object {
		body := object{"name": "Machine", "description": "", "role_id": s.roleID("viewer")}
		maps.Copy(body, change)
		return body
	}
	works("at first", http.StatusOK)
	owner.must(http.MethodPut, org+"/service-accounts/"+id, terms(object{"disabled": true}))
	works("of a disabled account", http.StatusUnauthorized)
	for name, change := range map[string]object{"without disabled": {}, "with null": {"disabled": nil}} {
		refused(t, name, owner.call(http.MethodPut, org+"/service-accounts/"+id, terms(change)), http.StatusUnprocessableEntity, "validation_failed")
		works("after an edit "+name, http.StatusUnauthorized)
	}
	fields := strings.TrimSuffix(string(asRaw(t, terms(nil))), "}")
	for _, spelled := range []string{
		`"disabled":true,"DISABLED":false`, `"DISABLED":false,"disabled":true`, `"disabled":true,"disabled":false`, `"disabled":true,"di\u017fabled":false`,
		`"disabled":true,"dis\u0061bled":false`, `"DISABLED":false`,
	} {
		r := owner.call(http.MethodPut, org+"/service-accounts/"+id, json.RawMessage(fields+","+spelled+"}"))
		refused(t, "with "+spelled, r, http.StatusBadRequest, "invalid_body")
		works("after an edit with "+spelled, http.StatusUnauthorized)
	}
	owner.must(http.MethodPut, org+"/service-accounts/"+id, terms(object{"disabled": false}))
	works("of an enabled account", http.StatusOK)
}

func TestTheHolderOfAccessIsNamedOnce(t *testing.T) {
	t.Parallel()
	s := populate(t)
	route := s.route("PUT /api/v1/orgs/{org}/projects/{project}/access")
	ready := s.visitor(route, authz.RoleOwner).ready(route)
	member, other := ready.person(s.home, "viewer"), ready.person(s.home, "viewer")
	holder := func(id string) json.RawMessage {
		return json.RawMessage(`{"role_id":"` + s.roleID("viewer") + `","holder":{"type":"member",` + id + `}}`)
	}
	s.unchanged("an ambiguous holder", func() {
		for _, id := range []string{
			`"id":"` + member.userID + `","ID":"` + other.userID + `"`, `"ID":"` + other.userID + `","id":"` + member.userID + `"`,
			`"id":"` + member.userID + `","id":"` + other.userID + `"`, `"Id":"` + member.userID + `"`,
		} {
			refused(t, id, ready.call(route.Method, ready.at, holder(id)), http.StatusBadRequest, "invalid_body")
		}
	})
	ready.must(route.Method, ready.at, holder(`"id":"`+member.userID+`"`))
}

func TestOnlyAnExplicitNullMakesAKeyForTheOrganization(t *testing.T) {
	t.Parallel()
	s := populate(t)
	org := "/api/v1/orgs/" + s.home.slug
	owner := s.person(s.home, authz.RoleOwner)
	machine, _ := s.machine(s.home, s.roleID("admin"))
	project := s.value(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'one', 'One') RETURNING id::text`, s.home.id)
	s.run(`INSERT INTO projects (organization_id, slug, name) VALUES ($1, 'two', 'Two')`, s.home.id)
	for _, path := range []string{org + "/api-keys", org + "/service-accounts/" + machine + "/api-keys"} {
		key := func() object {
			return object{"name": unique("Key"), "scopes": []string{"org:read", "project:read"}, "expires_at": soon()}
		}
		s.unchanged(path, func() {
			refused(t, path+" without a project", owner.call(http.MethodPost, path, key()), http.StatusUnprocessableEntity, "validation_failed")
		})
		s.unchanged(path+" with two spellings of the project", func() {
			fields, exact := strings.TrimSuffix(string(asRaw(t, key())), "}"), `"project_id":"`+project+`"`
			for _, spelled := range []string{exact + `,"PROJECT_ID":null`, `"PROJECT_ID":null,` + exact, exact + `,"project_id":null`, `"project_id":null,` + exact, `"Project_Id":null`} {
				refused(t, path+" with "+spelled, owner.call(http.MethodPost, path, json.RawMessage(fields+","+spelled+"}")), http.StatusBadRequest, "invalid_body")
			}
		})
		for want, value := range map[string]any{"one two": nil, "one": project} {
			body := key()
			body["project_id"] = value
			made := read[struct {
				Secret    string
				ProjectID *string `json:"project_id"`
			}](t, owner.must(http.MethodPost, path, body))
			if (made.ProjectID == nil) != (value == nil) || made.ProjectID != nil && *made.ProjectID != project {
				t.Errorf("%s for the project %v names another", path, value)
			}
			program := s.browser()
			program.key = made.Secret
			if got := program.projects(s.home); got != want {
				t.Errorf("a key of %s for the project %v reaches %q, want %q", path, value, got, want)
			}
			for _, slug := range []string{"one", "two"} {
				if r := program.call(http.MethodGet, org+"/projects/"+slug, nil); (r.StatusCode == http.StatusOK) != strings.Contains(want, slug) {
					t.Errorf("a key of %s for the project %v: %s = %d", path, value, slug, r.StatusCode)
				}
			}
		}
	}
}

func (b *browser) projects(o organization) string {
	b.t.Helper()
	var found []string
	for cursor := ""; ; {
		page := read[struct {
			Data []struct{ Slug string }
			Next *string `json:"next_cursor"`
		}](b.t, b.must(http.MethodGet, "/api/v1/orgs/"+o.slug+"/projects?limit=1&cursor="+cursor, nil))
		for _, project := range page.Data {
			found = append(found, project.Slug)
		}
		if page.Next == nil {
			return strings.Join(found, " ")
		}
		if cursor = *page.Next; len(page.Data) == 0 {
			b.t.Fatal("an empty page has a cursor")
		}
	}
}
