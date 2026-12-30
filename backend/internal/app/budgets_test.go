package app_test

import (
	"net/http"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
)

func (s *scene) answered(callers, each int, ask func(i int) answer) (allowed int64) {
	s.t.Helper()
	var count atomic.Int64
	s.atOnce(callers, func(i int) {
		for range each {
			switch r := ask(i); r.StatusCode {
			case http.StatusOK:
				count.Add(1)
			case http.StatusTooManyRequests:
				if r.Header.Get("Retry-After") == "" {
					s.t.Error("the refusal does not say how long to wait")
				}
			default:
				s.t.Errorf("%d %s", r.StatusCode, r.body)
			}
		}
	})
	return count.Load()
}

func (s *scene) stopTheClock() (pass func(time.Duration)) {
	now := time.Now()
	s.app.API.Now = func() time.Time { return now }
	return func(d time.Duration) { now = now.Add(d) }
}

func TestBudgets(t *testing.T) {
	t.Run("one account at many addresses", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		pass := s.stopTheClock()
		person := s.person(s.home, "viewer")
		var tabs []*browser
		for range 8 {
			tabs = append(tabs, person.alsoSignedIn())
		}
		ask := func(i int) answer { return tabs[i].call(http.MethodGet, "/api/v1/me", nil) }
		if allowed := s.answered(len(tabs), 40, ask); allowed != 300 {
			t.Errorf("one account was stopped after %d requests at once", allowed)
		}
		if !s.person(s.home, "viewer").hasSession() {
			t.Error("another account is stopped too")
		}
		pass(time.Second)
		if allowed := s.answered(len(tabs), 5, ask); allowed != 30 {
			t.Errorf("one account was stopped after %d requests in the next second", allowed)
		}
	})

	t.Run("many accounts of one organization", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		pass := s.stopTheClock()
		var people []*browser
		for range 12 {
			people = append(people, s.person(s.home, "viewer"))
		}
		ask := func(b *browser, o organization) answer { return b.call(http.MethodGet, "/api/v1/orgs/"+o.slug, nil) }
		if allowed := s.answered(len(people), 45, func(i int) answer { return ask(people[i], s.home) }); allowed != 500 {
			t.Errorf("one organization was stopped after %d requests at once", allowed)
		}
		if r := ask(s.person(s.other, "viewer"), s.other); r.StatusCode != http.StatusOK || !people[0].hasSession() {
			t.Errorf("another organization, or what does not belong to one, is stopped too: %d", r.StatusCode)
		}
		pass(time.Second)
		if allowed := s.answered(len(people), 5, func(i int) answer { return ask(people[i], s.home) }); allowed != 50 {
			t.Errorf("one organization was stopped after %d requests in the next second", allowed)
		}
	})

	t.Run("what one account is refused", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		pass := s.stopTheClock()
		person := s.person(s.home, "viewer")
		try := func(times, recorded int) {
			t.Helper()
			for i := range times {
				r := person.call(http.MethodPatch, "/api/v1/orgs/"+s.home.slug, object{"name": "Changed"})
				if i < recorded {
					refused(t, "a change without the right", r, http.StatusForbidden, "permission_denied")
				} else {
					refused(t, "one change too many without the right", r, http.StatusTooManyRequests, "rate_limited")
				}
				if events := len(s.events(r.Header.Get("X-Request-Id"))); events != 0 != (i < recorded) || events > 1 {
					t.Errorf("refusal %d writes %d events", i+1, events)
				}
			}
		}
		try(62, 60)
		pass(2 * time.Second)
		try(2, 1)
	})
}

func TestTheLastPlaceIsGivenOnce(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		operators := []*browser{s.operator, s.person(organization{}, instanceAdmin)}
		s.run(`INSERT INTO organizations (slug, name) SELECT 'filler-' || n, 'Filler' FROM generate_series(1, 1000 - (SELECT count(*) FROM organizations)) n`)
		s.run(`INSERT INTO identity_providers (name, issuer, client_id, sealed_client_secret) SELECT 'Filler', 'https://filler-' || n || '.example.com', 'filler', '\x00' FROM generate_series(1, 20) n`)
		for table, c := range map[string]struct {
			path string
			most int
			body func(i int) object
		}{
			"organizations": {"/api/v1/admin/organizations", 1000, func(int) object { return object{"name": unique("Organization")} }},
			"identity_providers": {"/api/v1/admin/sign-in-providers", 20, func(int) object {
				return object{"name": "Provider", "issuer": openidtest.IssuerNamed(unique("p")), "client_id": openidtest.ClientID, "client_secret": openidtest.ClientSecret}
			}},
		} {
			for range 5 {
				execute(t, s.owner, `DELETE FROM `+table+` WHERE id = (SELECT id FROM `+table+` WHERE name = 'Filler' LIMIT 1)`)
				create := func(i int) func() answer {
					return func() answer { return operators[i].call(http.MethodPost, c.path, c.body(i)) }
				}
				got := s.together(create(0), create(1))
				if count := s.value(`SELECT count(*)::text FROM ` + table); !slices.Equal(got, []int{http.StatusCreated, http.StatusConflict}) || count != strconv.Itoa(c.most) {
					t.Errorf("the last place of %s twice at once: %v, now %s", table, got, count)
				}
			}
		}
	})(t)
}
