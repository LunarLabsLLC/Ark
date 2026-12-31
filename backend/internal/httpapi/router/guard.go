package router

import (
	"cmp"
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"

	"github.com/LunarLabsLLC/Ark/backend/internal/apikeys"
	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

const (
	refusalsPerSecond = 0.5
	refusalBurst      = 60
)

func (rt *Router) trusts(ip netip.Addr) bool {
	return slices.ContainsFunc(rt.TrustedProxies, func(p netip.Prefix) bool { return p.Contains(ip) })
}

func (rt *Router) overHTTPS(r *http.Request) bool {
	stated := strings.Split(strings.Join(r.Header.Values("X-Forwarded-Proto"), ","), ",")
	return r.TLS != nil || rt.trusts(peer(r)) && !slices.ContainsFunc(stated, func(proto string) bool { return strings.TrimSpace(proto) != "https" })
}

func sendsSecret(r *http.Request) bool {
	return len(r.Header.Values("Cookie")) > 0 || len(r.Header.Values("Authorization")) > 0
}

func httpsRequired() error {
	return problem.Forbidden("https_required", "Ark accepts this over HTTPS only. Nothing that was sent has been used. If a proxy ends HTTPS, the operator has to list it.")
}

func (rt *Router) guard(route Route, w http.ResponseWriter, r *http.Request) error {
	if route.Access != Everyone && !rt.overHTTPS(r) {
		return httpsRequired()
	}
	if route.Access > Member {
		if err := rt.Agents.Check(); err != nil {
			return err
		}
	}
	rq := &transport.Request{Request: declaredInput(route, r), W: w, Session: cookie(r, transport.SessionCookie), Attempt: cookie(r, transport.AttemptCookie)}
	key, sent := strings.CutPrefix(rq.Header.Get("Authorization"), "Bearer ")
	origin, proof := rq.Header.Get("Origin"), rq.Header.Get("X-Csrf-Token")
	for _, name := range []string{"Authorization", "Cookie", "Origin", "User-Agent", "X-Csrf-Token"} {
		rq.Header.Del(name)
	}
	if route.Access > Member {
		return rt.serveAgent(route, rq, key)
	}
	if route.Access >= SignedIn {
		principal, err := rt.authenticate(rq, secret.New(key), sent)
		if err != nil {
			return err
		}
		if wait, ok := rt.actors.Allow(principal.ActorID(), rt.Now()); !ok {
			return problem.TooMany(wait)
		}
		principal.NeedsRecentSignIn, principal.NeedsNewSignIn = route.Recent, route.New
		rq.Request = rq.WithContext(authz.WithPrincipal(rq.Context(), principal))
	}
	err := rt.authorize(route, rq, origin, proof)
	if err == nil {
		err = serve(route, rq)
	}
	return rt.recordRefusal(route, rq, err)
}

func (rt *Router) serveAgent(route Route, rq *transport.Request, shown string) (err error) {
	if route.Access != EnrollingAgent {
		if rq.Machine, err = rt.Agents.Authenticate(rq.Context(), rq.TLS, shown, route.Access == FetchingAgent); err != nil {
			return err
		}
		if wait, ok := rt.actors.Allow(rq.Machine.ID, rt.Now()); !ok {
			return problem.TooMany(wait)
		}
	}
	return serve(route, rq)
}

func cookie(r *http.Request, name string) secret.Secret {
	found := r.CookiesNamed(name)
	if len(found) != 1 {
		return secret.Secret{}
	}
	return secret.New(found[0].Value)
}

func (rt *Router) authenticate(rq *transport.Request, key secret.Secret, sent bool) (authz.Principal, error) {
	if sent {
		principal, err := rt.keys.Authenticate(rq.Context(), key)
		if errors.Is(err, apikeys.ErrInvalid) {
			err = authz.Unauthenticated()
		}
		return principal, err
	}
	principal, err := rt.sessions.Authenticate(rq.Context(), rq.Session)
	if errors.Is(err, sessions.ErrNone) {
		err = authz.Unauthenticated()
	}
	return principal, err
}

func (rt *Router) authorize(route Route, rq *transport.Request, origin, proof string) error {
	principal := rq.Principal()
	if route.Access >= SignedIn && !principal.IsPerson() && (route.Changes() || route.Access != Member) {
		return problem.Forbidden("people_only", "This is for people. An API key cannot do it.")
	}
	if route.Changes() {
		if err := rt.checkOrigin(route, rq, origin, proof); err != nil {
			return err
		}
	}
	if route.Access == InstanceAdministrator && !principal.InstanceAdmin {
		return problem.NoSuchRoute()
	}
	if route.Access == Member {
		var err error
		target := authz.Target{Org: rq.PathValue("org"), Project: rq.PathValue("project"), AnyProject: route.AnyProject}
		if rq.Grant, err = authz.Authorize(rq.Context(), rt.Pool, principal, target, route.Needs); err != nil {
			return err
		}
		if wait, ok := rt.organizations.Allow(rq.Grant.OrgID, rt.Now()); !ok {
			return problem.TooMany(wait)
		}
	}
	return principal.CheckRecentSignIn(rq.Context(), rt.Pool)
}

func (rt *Router) checkOrigin(route Route, rq *transport.Request, origin, proof string) error {
	if origin != rt.PublicURL {
		return problem.Forbidden("foreign_origin", "This request does not come from the web app of this Ark.")
	}
	held := rq.Session
	if route.Access == DuringSignIn {
		held = rq.Attempt
	}
	if route.Access < DuringSignIn {
		var live bool
		var err error
		if held, live, err = rt.liveCookie(rq); err != nil || !live {
			return err
		}
	}
	if !transport.ProvesOrigin(held, proof) {
		return problem.Forbidden("csrf_token_invalid", "The request has no valid CSRF token. Load the page again.")
	}
	return nil
}

func (rt *Router) liveCookie(rq *transport.Request) (held secret.Secret, live bool, err error) {
	_, err = rt.sessions.Authenticate(rq.Context(), rq.Session)
	if !errors.Is(err, sessions.ErrNone) {
		return rq.Session, err == nil, err
	}
	live, err = rt.sessions.HasAttempt(rq.Context(), rq.Attempt)
	return rq.Attempt, live, err
}

func serve(route Route, rq *transport.Request) error {
	if err := limitBody(rq, route.MaxBody); err != nil {
		return err
	}
	if route.List {
		if err := readPage(rq); err != nil {
			return err
		}
	}
	return route.Handler(rq)
}

var refusals = []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusConflict}

func (rt *Router) recordRefusal(route Route, rq *transport.Request, err error) error {
	refusal, known := errors.AsType[*problem.Error](err)
	principal := rq.Principal()
	if !known || !route.Changes() || principal.ActorID() == "" || !slices.Contains(refusals, refusal.Status) && refusal.Reason == "" {
		return err
	}
	if wait, ok := rt.refusals.Allow(principal.ActorID(), rt.Now()); !ok {
		return problem.TooMany(wait)
	}
	if recordErr := audit.Record(rq.Context(), rt.Pool, audit.Entry{
		Action: route.Action, Refused: cmp.Or(refusal.Reason, refusal.Code), OrgID: rq.Grant.OrgID, ProjectID: rq.Grant.ProjectID, Target: targetOf(route, rq),
	}); recordErr != nil {
		return recordErr
	}
	return err
}

func targetOf(route Route, rq *transport.Request) audit.Target {
	target := audit.Target{Type: "route", Name: route.Pattern()}
	for part := range strings.SplitSeq(route.Path, "/") {
		if name, named := strings.CutPrefix(part, "{"); named {
			target.Type, target.ID = strings.TrimSuffix(name, "}"), nil
			if value := rq.PathValue(target.Type); validate.UUID(value) {
				target.ID = &value
			}
		}
	}
	return target
}
