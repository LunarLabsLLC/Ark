package app_test

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/openid/openidtest"
)

func (v *visitor) returns(back string, meanwhile func(v *visitor)) {
	v.t.Helper()
	tab := *v.browser
	v.idp.Tamper(func(openidtest.Claims) { meanwhile(&visitor{browser: &tab, values: v.values}) })
	defer v.idp.Tamper(nil)
	v.must(http.MethodGet, back, nil)
}

func TestWhatChangesWhileTheProviderAnswers(t *testing.T) {
	const connected, entered, given, late = "account.provider_connect done", "session.start done", "session.start cancelled", "session.start expired"
	for name, c := range map[string]struct {
		act                           func(v *visitor)
		connecting, entering, invited string
	}{
		"nothing": {func(*visitor) {}, connected, entered, late},
		"the person cancelled": {func(v *visitor) {
			v.call(http.MethodDelete, "/api/v1/auth/attempt", nil)
		}, "account.provider_connect cancelled", given, given},
		"the attempt expired": {func(v *visitor) {
			v.run(`UPDATE sign_in_attempts SET expires_at = clock_timestamp()`)
		}, "account.provider_connect expired", late, late},
		"the client secret changed": {func(v *visitor) {
			v.operator.call(http.MethodPatch, "/api/v1/admin/sign-in-providers/"+v.values["provider"], object{"client_secret": openidtest.ClientSecret})
		}, "", "", ""},
		"an hour passed": {func(v *visitor) {
			v.run(`UPDATE sessions SET authenticated_at = now() - interval '61 minutes' WHERE user_id = nullif($1, '')::uuid`, v.userID)
		}, "account.provider_connect signed_out", entered, late},
		"the person signed out": {func(v *visitor) {
			v.run(`DELETE FROM sessions WHERE user_id = nullif($1, '')::uuid`, v.userID)
		}, "", entered, late},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := populate(t)
			count := func(table, userID string) string {
				return s.value(`SELECT count(*)::text FROM `+table+` WHERE user_id = $1`, userID)
			}

			route := s.route("POST /api/v1/me/providers/{provider}/connect")
			v := s.visitor(route, "viewer")
			other := v.alsoSignedIn()
			s.idp.SignInAs(openidtest.Claims{"sub": unique("subject"), "email": v.email, "email_verified": true, "name": v.name})
			own := v.sessionID()
			s.endsAs("connecting", c.connecting, func() {
				started := read[struct{ Address string }](t, v.must(route.Method, v.path(route), nil))
				v.returns(s.idp.Authorize(t, started.Address).RequestURI(), func(v *visitor) {
					if c.act(v); s.value(`SELECT count(*)::text FROM sessions WHERE user_id = $1`, v.userID) == "0" {
						other.signedIn()
					}
				})
			})
			identities, others := count("user_identities", v.userID), s.value(`SELECT count(*)::text FROM sessions WHERE user_id = $1 AND id <> $2`, v.userID, own)
			if (identities == "1") != (c.connecting == connected) || (others == "0") != (c.connecting == connected) {
				t.Errorf("connecting: %s connections and %s other sessions", identities, others)
			}

			person := s.person(s.home, "viewer")
			v = s.visitor(s.route(callback), "")
			v.connected(person, v.values["provider"])
			s.endsAs("signing in", c.entering, func() { v.returns(v.leave(object{}), c.act) })
			if v.hasSession() != (c.entering == entered) || (count("sessions", person.userID) == "2") != (c.entering == entered) {
				t.Errorf("signing in: %s sessions", count("sessions", person.userID))
			}

			v = s.visitor(s.route(callback), "")
			v.invited()
			s.endsAs("an invited person", c.invited, func() {
				v.returns(v.leave(object{"invitation": v.values["held"]}), c.act)
				if c.entering == entered {
					v.at("register")
					return
				}
				v.at("none")
				refused(t, "making the account", v.call(http.MethodPost, "/api/v1/auth/attempt/register", object{"name": "Invited"}), http.StatusConflict, "sign_in_stopped")
			})
		})
	}
}

func TestProviderThatSomebodyNeeds(t *testing.T) {
	t.Parallel()
	s := populate(t)
	v := s.visitor(s.route(callback), "")
	administers := "/api/v1/admin/sign-in-providers/" + v.values["provider"]
	administrator := s.person(organization{}, instanceAdmin)
	v.connected(administrator, v.values["provider"])
	v.must(http.MethodGet, v.leave(object{}), nil)
	s.run(`UPDATE sessions SET authenticated_at = now() WHERE user_id = $1`, administrator.userID)
	for _, change := range []object{{"client_id": "another"}, {"client_id": openidtest.ClientID, "client_secret": openidtest.ClientSecret}} {
		if v.must(http.MethodPatch, administers, change); !v.hasSession() {
			t.Fatal("whoever changes the client loses the session in which they can correct it")
		}
	}

	dependent := s.person(s.home, authz.RoleOwner)
	v.connected(dependent, v.values["provider"])
	s.run(`UPDATE users SET password_hash = NULL, password_changed_at = NULL WHERE id = $1`, dependent.userID)
	s.unchanged("deleting the only way in of somebody else", func() {
		refused(t, "deleting the only way in of somebody else", s.operator.call(http.MethodDelete, administers, nil), http.StatusConflict, "provider_needed")
	})
	s.operator.must(http.MethodPatch, administers, object{"enabled": false})
	refused(t, "deleting it after turning it off", s.operator.call(http.MethodDelete, administers, nil), http.StatusConflict, "provider_needed")
	s.operator.must(http.MethodPatch, administers, object{"enabled": true})
	again := s.browser()
	(&visitor{browser: again, values: v.values}).must(http.MethodGet, (&visitor{browser: again, values: v.values}).leave(object{}), nil)
	if !again.hasSession() {
		t.Error("the owner who needs the provider cannot sign in any more")
	}
	dependent.signedIn()
	dependent.must(http.MethodPut, "/api/v1/me/password", object{"current_password": "", "new_password": nextPassword})
	s.operator.must(http.MethodDelete, administers, nil)
}

func (s *scene) testsProvider(issuer string) answer {
	s.t.Helper()
	made := read[struct{ ID string }](s.t, s.operator.must(http.MethodPost, "/api/v1/admin/sign-in-providers", object{
		"name": "Provider", "issuer": issuer, "client_id": openidtest.ClientID, "client_secret": openidtest.ClientSecret,
	}))
	return s.operator.call(http.MethodPost, "/api/v1/admin/sign-in-providers/"+made.ID+"/test", nil)
}

func TestProvidersAndTheAddressesOfArk(t *testing.T) {
	const failover = "93.184.215.14"
	t.Parallel()
	db, idp := migrated(t), openidtest.Start(t)
	cfg := configure(t, db.application.String())
	cfg.HTTPAddr, cfg.MetricsAddr = ":0", ":0"
	two := *db.application
	two.Host += "," + failover + ":5432"
	s := populated(t, launchOn(t, db, cfg, idp.Network(), connect(t, two.String())), idp)
	for _, address := range []string{openidtest.IssuerNamed("public"), openidtest.IssuerNamed("public") + ":5433"} {
		if r := s.testsProvider(address); r.StatusCode != http.StatusNoContent {
			t.Errorf("a provider at %s, while Ark listens everywhere = %d %s", address, r.StatusCode, r.body)
		}
	}
	refused(t, "a provider at the second server of the database", s.testsProvider(openidtest.IssuerNamed("alias")+":5432"), http.StatusBadGateway, "connection_failed")
}

type connectedTo struct {
	net.Conn
	at net.Addr
}

func (c connectedTo) RemoteAddr() net.Addr { return c.at }

func TestTheDatabaseServerThatTheNameLeftBehind(t *testing.T) {
	t.Parallel()
	const first, second = "93.184.215.14:5434", "93.184.215.14:5435"
	db, idp := migrated(t), openidtest.Start(t)
	var server atomic.Value
	server.Store(first)
	own := connect(t, db.application.String()).Config()
	own.ConnConfig.DialFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := new(net.Dialer).DialContext(ctx, network, address)
		return connectedTo{conn, net.TCPAddrFromAddrPort(netip.MustParseAddrPort(server.Load().(string)))}, err
	}
	pool, err := pgxpool.NewWithConfig(t.Context(), own)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	network := idp.Network()
	dial, dialed := network.Dial, []string{}
	network.Dial = func(ctx context.Context, to netip.AddrPort) (net.Conn, error) {
		dialed = append(dialed, to.String())
		return dial(ctx, to)
	}
	s := populated(t, launchOn(t, db, configure(t, db.application.String()), network, pool), idp)
	try := func(when, port string, open bool) {
		t.Helper()
		dialed = nil
		r := s.testsProvider(openidtest.IssuerNamed(unique("p")) + ":" + port)
		if open && (r.StatusCode != http.StatusNoContent || !slices.Contains(dialed, "93.184.215.14:"+port)) {
			t.Errorf("%s: a provider at port %s = %d %s after connections to %q", when, port, r.StatusCode, r.body, dialed)
		}
		if !open {
			refused(t, when, r, http.StatusBadGateway, "connection_failed")
			if len(dialed) > 0 {
				t.Errorf("%s: Ark connected to %q", when, dialed)
			}
		}
	}
	try("beside the database server", "5435", true)
	try("at the database server", "5434", false)
	server.Store(second)
	pool.Reset()
	try("at the next database server", "5435", false)
	try("at the server before it", "5434", false)
	try("beside both", "5436", true)
}
