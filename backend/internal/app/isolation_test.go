package app_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
)

var isolations = []string{"read committed", "repeatable read", "serializable"}

func connectAt(t *testing.T, address url.URL, isolation string) *pgxpool.Pool {
	t.Helper()
	query := address.Query()
	query.Set("default_transaction_isolation", isolation)
	address.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	pool, err := pgxpool.New(t.Context(), address.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var usual string
	if err := pool.QueryRow(t.Context(), `SHOW transaction_isolation`).Scan(&usual); err != nil || usual != isolation {
		t.Fatalf("this test is not at %s but at %s: %v", isolation, usual, err)
	}
	return pool
}

func underEveryIsolation(test func(t *testing.T, s *scene)) func(t *testing.T) {
	return func(t *testing.T) {
		for _, isolation := range isolations {
			t.Run(isolation, func(t *testing.T) {
				t.Parallel()
				db, idp := migrated(t), openidtest.Start(t)
				in := launchOn(t, db, configure(t, db.application.String()), idp.Network(), connectAt(t, *db.application, isolation))
				test(t, populated(t, in, idp))
			})
		}
	}
}

func (s *scene) together(calls ...func() answer) []int {
	s.t.Helper()
	statuses := make([]int, len(calls))
	s.atOnce(len(calls), func(i int) { statuses[i] = calls[i]().StatusCode })
	slices.Sort(statuses)
	return statuses
}

func TestOnlyOneOfTwoAtOnce(t *testing.T) {
	underEveryIsolation(func(t *testing.T, s *scene) {
		inviting := s.visitor(s.route("POST /api/v1/orgs/{org}/invitations"), authz.RoleOwner)
		count := func(what, id string) string {
			return s.value(`SELECT count(*)::text FROM `+what+` WHERE user_id = $1`, id)
		}
		for range 5 {
			guest := s.person(organization{}, stranger)
			held := object{"token": inviting.invitation(guest.email)}
			tabs := []*browser{guest, guest.alsoSignedIn()}
			accept := func(b *browser) func() answer {
				return func() answer { return b.call(http.MethodPost, "/api/v1/invitations/accept", held) }
			}
			if got := s.together(accept(tabs[0]), accept(tabs[1])); !slices.Equal(got, []int{http.StatusNoContent, http.StatusNotFound}) || count("memberships", guest.userID) != "1" {
				t.Errorf("one invitation twice: %v", got)
			}

			person := s.person(s.home, "viewer")
			person.addsPasskey()
			person.addsPasskey()
			s.run(`UPDATE users SET password_hash = NULL, password_changed_at = NULL WHERE id = $1`, person.userID)
			first := s.value(`SELECT min(id::text) FROM passkeys WHERE user_id = $1`, person.userID)
			second := s.value(`SELECT max(id::text) FROM passkeys WHERE user_id = $1`, person.userID)
			remove := func(id string) func() answer {
				tab := *person
				return func() answer { return tab.call(http.MethodDelete, "/api/v1/me/passkeys/"+id, nil) }
			}
			if got := s.together(remove(first), remove(second)); !slices.Equal(got, []int{http.StatusNoContent, http.StatusConflict}) || count("passkeys", person.userID) != "1" {
				t.Errorf("the last two ways to sign in at once: %v, %s left", got, count("passkeys", person.userID))
			}

			v := s.visitorIn(s.home, s.route("GET /api/v1/auth/providers/{provider}/callback"), person)
			v.connected(person, v.values["provider"])
			ends := func() answer {
				return s.operator.call(http.MethodDelete, "/api/v1/admin/sign-in-providers/"+v.values["provider"], nil)
			}
			left := s.value(`SELECT id::text FROM passkeys WHERE user_id = $1`, person.userID)
			if got := s.together(remove(left), ends); !slices.Equal(got, []int{http.StatusNoContent, http.StatusConflict}) {
				t.Errorf("the last passkey and the provider of an account at once: %v", got)
			}
			s.run(`DELETE FROM identity_providers`)
		}
	})(t)
}
