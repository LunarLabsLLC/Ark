package app_test

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/telemetry"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/token"
	"github.com/LunarLabsLLC/Ark/backend/internal/webapp"
	"github.com/LunarLabsLLC/Ark/packages/contracts"
)

func routerWith(routes ...router.Route) (*router.Router, error) {
	return router.New(routes, router.Options{
		Log: slog.New(slog.DiscardHandler), Durations: telemetry.NewRequestDurations(prometheus.NewRegistry()),
		TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")},
	})
}

func withoutServices(web transport.Handler) httpapi.Services {
	return httpapi.Services{Ready: func(context.Context) error { return nil }, Web: web, Accounts: &identity.Service{}}
}

func TestA1(t *testing.T) {
	t.Run("authz-route-without-rule", func(t *testing.T) {
		existing := append(httpapi.Routes(withoutServices(nil)), httpapi.MetricsRoutes(prometheus.NewRegistry())...)
		if _, err := routerWith(existing...); err != nil {
			t.Fatalf("the real routes do not start: %v", err)
		}
		for i, route := range existing {
			for _, rule := range []router.Access{0, -1, 10, 99} {
				routes := slices.Clone(existing)
				routes[i].Access = rule
				rt, err := routerWith(routes...)
				if rt != nil || err == nil || !strings.Contains(err.Error(), route.Pattern()) {
					t.Errorf("%s with rule %d: %v", route.Pattern(), rule, err)
				}
			}
		}
	})
}

const (
	answerPolicy = "default-src 'none'; frame-ancestors 'none'"
	pagePolicy   = "default-src 'none'; script-src 'self'; style-src 'self'; font-src 'self'; img-src 'self'; connect-src 'self'; " +
		"manifest-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"
)

func eventStream(header http.Header) bool {
	return strings.Contains(strings.ToLower(strings.Join(header.Values("Content-Type"), ",")), "event-stream")
}

func strict(t *testing.T, name string, header http.Header) {
	t.Helper()
	if eventStream(header) {
		t.Errorf("%s is an event stream", name)
	}
	for field, want := range map[string]string{
		"Cache-Control": "private, no-store", "Cross-Origin-Opener-Policy": "same-origin", "Cross-Origin-Resource-Policy": "same-origin",
		"Referrer-Policy": "no-referrer", "Strict-Transport-Security": "max-age=31536000", "X-Content-Type-Options": "nosniff",
	} {
		if got := header.Values(field); len(got) != 1 || got[0] != want {
			t.Errorf("%s has %s %q, want %q", name, field, got, want)
		}
	}
	want := []string{answerPolicy}
	if strings.HasPrefix(header.Get("Content-Type"), "text/html") {
		want = []string{pagePolicy}
	} else if header.Get("Content-Range") != "" {
		want = []string{answerPolicy, pagePolicy}
	}
	if policy := header.Values("Content-Security-Policy"); len(policy) != 1 || !slices.Contains(want, policy[0]) {
		t.Errorf("%s has the policy %q, want one of %q", name, policy, want)
	}
}

func TestA9(t *testing.T) {
	t.Run("web-foreign-origin", func(t *testing.T) {
		t.Parallel()
		s := populate(t)
		for _, route := range s.app.API.Routes() {
			if !route.Changes() {
				continue
			}
			ready := s.visitor(route, authz.RoleOwner).ready(route)
			attempts := map[string][]string{"foreign_origin": {
				"Origin: https://evil.example", "Origin: null", "Origin: ", "Origin: http://ark.test", "Origin: https://ark.test:8443", "Origin: https://ark.test.evil.example",
			}}
			if route.Access >= router.DuringSignIn {
				attempts["csrf_token_invalid"] = []string{"X-Csrf-Token: ", "X-Csrf-Token: " + transport.CSRFToken(secret.New("another session"))}
			}
			s.unchanged(route.Pattern(), func() {
				for code, headers := range attempts {
					for _, header := range headers {
						r := ready.perform(header)
						refused(t, route.Pattern()+" with "+header, r, http.StatusForbidden, code)
						if len(r.Cookies()) > 0 || r.Header.Get("Access-Control-Allow-Origin") != "" {
							t.Errorf("%s with %s sets a cookie or allows another origin", route.Pattern(), header)
						}
					}
				}
			})
			if r := ready.perform(); r.StatusCode >= http.StatusBadRequest {
				t.Errorf("%s with the right origin = %d %s", route.Pattern(), r.StatusCode, r.body)
			}
			if route.Access == router.AtSignIn {
				s.entersWithCookies(route)
			}
			s.run(`DELETE FROM identity_providers`)
		}
	})

	t.Run("web-headers-every-route", func(t *testing.T) {
		t.Parallel()
		in := start(t)
		statuses := map[int]bool{}
		check := func(name string, r answer) {
			t.Helper()
			statuses[r.StatusCode] = true
			strict(t, name+" ("+r.Status+")", r.Header)
		}
		for i, call := range in.everyRoute() {
			from := fmt.Sprintf("X-Forwarded-For: 198.51.100.%d", i)
			for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions, "OTHER"} {
				check(call.name+" as "+method, send(t, method, call.url, nil, from))
			}
			check(call.name+" with a body", send(t, call.method, call.url, strings.NewReader("x"), from))
			check(call.name+" with an impossible range", send(t, call.method, call.url, nil, from, "Range: bytes=999999999-"))
		}
		for _, base := range []string{in.api, in.metrics} {
			for _, path := range []string{"/nothing/here", "/api/v1/nothing", "/index.html", "//healthz", "/%2e%2e/healthz", "/api/v1/../v1/openapi.yaml"} {
				r := get(t, base+path)
				check(path, r)
				refused(t, path, r, http.StatusNotFound, "no_such_route")
			}
			for request, want := range map[string][]int{
				"OPTIONS * HTTP/1.1\r\nHost: ark\r\nConnection: close\r\n\r\n":                         {404},
				"GET / HTTP/1.1\r\nHost: ark\r\nX-Filler: " + strings.Repeat("x", 80<<10) + "\r\n\r\n": {431},
				"GET / HTTP/1.1\r\nHost: ark\r\nExpect: something\r\n\r\n":                             {417},
				"GET / HTTP/1.0\r\nExpect: something\r\n\r\n":                                          {417},
				"GET / HTTP/1.1\r\n\r\n":              {400},
				"nonsense\r\n\r\n":                    {400},
				"GET / HTTP/3.0\r\nHost: ark\r\n\r\n": {505},
				"POST / HTTP/1.1\r\nHost: ark\r\nTransfer-Encoding: nonsense\r\n\r\n":                     {501},
				"GET /none HTTP/1.1\r\nHost: ark\r\n\r\nGET / HTTP/1.1\r\n\r\n":                           {404, 400},
				"GET /none HTTP/1.1\r\nHost: ark\r\n\r\nGET / HTTP/1.1\r\nHost: ark\r\nExpect: x\r\n\r\n": {404, 417},
			} {
				answers := raw(t, base, request)
				var got []int
				for _, r := range answers {
					got = append(got, r.StatusCode)
					check(fmt.Sprintf("%.60q at %s", request, base), r)
					documented := strings.Contains(string(contracts.OpenAPI), fmt.Sprintf("`%d` without a body", r.StatusCode))
					if empty := r.body == ""; empty != documented {
						t.Errorf("%.60q = %d with the body %q, but the contract says without a body: %v", request, r.StatusCode, r.body, documented)
					}
				}
				if !slices.Equal(got, want) {
					t.Errorf("%.60q = %v, want %v", request, got, want)
				}
			}
		}
		in.pool.Close()
		check("not ready", get(t, in.api+"/readyz"))
		for range 5000 {
			if r := visit(t, in.app.API, http.MethodGet, "/healthz", "198.51.100.7"); r.StatusCode == http.StatusTooManyRequests {
				check("too fast", r)
				break
			}
		}
		panics, err := routerWith(router.Route{Method: "GET", Path: "/", Access: router.Everyone, Handler: func(*transport.Request) error { panic("broken") }})
		if err != nil {
			t.Fatal(err)
		}
		broken := httptest.NewServer(panics)
		defer broken.Close()
		check("panic", get(t, broken.URL))
		for _, want := range []int{200, 400, 404, 413, 416, 417, 429, 431, 500, 501, 503, 505} {
			if !statuses[want] {
				t.Errorf("no answer with status %d was checked, only %v", want, statuses)
			}
		}
	})
}

func (s *scene) entersWithCookies(route router.Route) {
	s.t.Helper()
	for state, c := range map[string]struct {
		session, attempt, live bool
	}{
		"a session": {true, false, true}, "a sign-in that has begun": {false, true, true}, "both": {true, true, true},
		"dead cookies": {true, true, false}, "no cookie": {false, false, false},
	} {
		execute(s.t, s.owner, `ALTER TABLE instance DISABLE TRIGGER USER`, `UPDATE instance SET setup_closed_at = NULL`, `ALTER TABLE instance ENABLE TRIGGER USER`)
		ready := s.visitor(route, "").ready(route)
		if c.attempt {
			ready.challenge(aloneWithPasskey)
		}
		if c.session {
			ready.session = s.person(s.home, "viewer").session
		}
		wrong := []string{"X-Csrf-Token: ", "X-Csrf-Token: " + transport.CSRFToken(secret.New("another"))}
		if c.session && c.attempt {
			wrong = append(wrong, "X-Csrf-Token: "+transport.CSRFToken(secret.New(ready.attempt)))
		}
		if c.live {
			s.unchanged(route.Pattern()+" with "+state, func() {
				for _, header := range wrong {
					r := ready.perform(header)
					refused(s.t, route.Pattern()+" with "+state+" and "+header, r, http.StatusForbidden, "csrf_token_invalid")
					if len(r.Cookies()) > 0 {
						s.t.Errorf("%s with %s and %s sets a cookie", route.Pattern(), state, header)
					}
				}
			})
			if r := ready.perform(); r.StatusCode >= http.StatusBadRequest {
				s.t.Errorf("%s with %s and its token = %d %s", route.Pattern(), state, r.StatusCode, r.body)
			}
			continue
		}
		s.run(`DELETE FROM sessions WHERE token_hash = $1`, token.Hash(ready.session))
		s.run(`DELETE FROM sign_in_attempts WHERE token_hash = $1`, token.Hash(ready.attempt))
		if r := ready.perform("X-Csrf-Token: "); r.StatusCode >= http.StatusBadRequest {
			s.t.Errorf("%s with %s and without a token = %d %s", route.Pattern(), state, r.StatusCode, r.body)
		}
	}
}

func raw(t *testing.T, base, request string) []answer {
	t.Helper()
	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", strings.TrimPrefix(base, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatal(err)
	}
	var answers []answer
	for wire := bufio.NewReader(conn); ; {
		if _, err := wire.Peek(1); errors.Is(err, io.EOF) {
			return answers
		}
		res, err := http.ReadResponse(wire, nil)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		answers = append(answers, answer{Response: res, body: string(body)})
	}
}

func visit(t *testing.T, handler http.Handler, method, path, address string) answer {
	t.Helper()
	r := httptest.NewRequestWithContext(t.Context(), method, path, nil)
	r.RemoteAddr = net.JoinHostPort(address, "1")
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return answer{Response: w.Result(), body: w.Body.String()}
}

type unsized struct{ io.Reader }

func refused(t *testing.T, name string, r answer, status int, code string) {
	t.Helper()
	if r.StatusCode != status || !strings.Contains(r.body, `"code":"`+code+`"`) {
		t.Errorf("%s = %d %s, want %d %s", name, r.StatusCode, r.body, status, code)
	}
}

func tooFast(t *testing.T) {
	const burst, greedy, other = 400, "198.51.100.7", "203.0.113.9"
	files, err := webapp.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, routes := range [][]router.Route{httpapi.Routes(withoutServices(webapp.Handler(files))), httpapi.MetricsRoutes(prometheus.NewRegistry())} {
		for _, route := range routes {
			rt, err := routerWith(routes...)
			if err != nil {
				t.Fatal(err)
			}
			name, path, want := route.Pattern(), anyPath(route), http.StatusOK
			if route.Access != router.Everyone {
				want = http.StatusForbidden
			}
			for i := range burst {
				if r := visit(t, rt, route.Method, path, greedy); r.StatusCode != want {
					t.Fatalf("%s: request %d = %d", name, i+1, r.StatusCode)
				}
			}
			r := visit(t, rt, route.Method, path, greedy)
			refused(t, name+" too fast", r, http.StatusTooManyRequests, "rate_limited")
			if wait := r.Header.Get("Retry-After"); wait != "1" {
				t.Errorf("%s: Retry-After = %q", name, wait)
			}
			if r := visit(t, rt, route.Method, path, other); r.StatusCode != want {
				t.Errorf("%s: another address got %d", name, r.StatusCode)
			}
			time.Sleep(time.Second)
			if r := visit(t, rt, route.Method, path, greedy); r.StatusCode != want {
				t.Errorf("%s: a second later = %d", name, r.StatusCode)
			}
		}
	}
}

func TestA10Limits(t *testing.T) {
	t.Run("limits-every-list-and-body", func(t *testing.T) {
		t.Parallel()
		synctest.Test(t, tooFast)
		s := populate(t)
		in := s.instance
		for _, route := range slices.Concat(in.app.API.Routes(), in.app.Metrics.Routes()) {
			handler, v := in.app.API, s.visitor(route, authz.RoleOwner)
			if route.Path == "/metrics" {
				handler = in.app.Metrics
			}
			v.body(route)
			large := strings.Repeat("x", int(route.MaxBody)+1)
			for kind, body := range map[string]io.Reader{"known": strings.NewReader(large), "unknown": unsized{strings.NewReader(large)}} {
				refused(t, route.Pattern()+" with a too large body of "+kind+" size", v.send(handler, route.Method, v.path(route), body), http.StatusRequestEntityTooLarge, "body_too_large")
			}
			for _, limit := range []string{"0", "201", "all"} {
				if route.List {
					refused(t, route.Pattern()+" with the limit "+limit, v.call(route.Method, v.path(route)+"?limit="+limit, nil), http.StatusUnprocessableEntity, "validation_failed")
				}
			}
		}
		for _, call := range in.everyRoute() {
			if r := send(t, call.method, call.url, nil, "X-Filler: "+strings.Repeat("x", 80<<10)); r.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
				t.Errorf("%s with 80 KiB of headers = %d", call.name, r.StatusCode)
			}
		}
		s.agentLimits()
		probes, err := routerWith(
			router.Route{Method: "POST", Path: "/body", Access: router.AtSignIn, MaxBody: 10, Handler: func(rq *transport.Request) error {
				body, err := io.ReadAll(rq.Body)
				if err != nil {
					return fmt.Errorf("read body: %w", err)
				}
				return rq.JSON(http.StatusOK, len(body))
			}},
			router.Route{Method: "GET", Path: "/list", Access: router.Everyone, List: true, Handler: func(rq *transport.Request) error {
				return rq.JSON(http.StatusOK, rq.Page.Limit)
			}},
		)
		if err != nil {
			t.Fatal(err)
		}
		probe := httptest.NewServer(probes)
		defer probe.Close()
		for _, size := range []int{0, 10, 11, 1 << 20} {
			for kind, body := range map[string]io.Reader{"known": strings.NewReader(strings.Repeat("x", size)), "unknown": unsized{strings.NewReader(strings.Repeat("x", size))}} {
				name, r := fmt.Sprintf("%d bytes of %s size", size, kind), send(t, http.MethodPost, probe.URL+"/body", body, "X-Forwarded-Proto: https")
				if size > 10 {
					refused(t, name, r, http.StatusRequestEntityTooLarge, "body_too_large")
				} else if r.StatusCode != http.StatusOK || strings.TrimSpace(r.body) != strconv.Itoa(size) {
					t.Errorf("%s = %d %s", name, r.StatusCode, r.body)
				}
			}
		}
		for limit, want := range map[string]string{"": "50", "1": "1", "200": "200"} {
			if r := get(t, probe.URL+"/list?limit="+limit); r.StatusCode != http.StatusOK || strings.TrimSpace(r.body) != want {
				t.Errorf("limit %q = %d %s", limit, r.StatusCode, r.body)
			}
		}
		for _, limit := range []string{"0", "-1", "201", "99999999999999999999", "all"} {
			refused(t, "limit "+limit, get(t, probe.URL+"/list?limit="+limit), http.StatusUnprocessableEntity, "validation_failed")
		}
	})
}
