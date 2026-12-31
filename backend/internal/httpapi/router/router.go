package router

import (
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/channel"
	"github.com/LunarLabsLLC/Ark/backend/internal/apikeys"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/sessions"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/ratelimit"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
)

type Access int

const (
	Everyone Access = iota + 1
	AtSignIn
	DuringSignIn
	SignedIn
	InstanceAdministrator
	Member
	EnrollingAgent
	Agent
	FetchingAgent
)

type Route struct {
	Method     string
	Path       string
	Access     Access
	Needs      authz.Permission
	AnyProject bool
	Recent     bool
	New        bool
	Action     string
	MaxBody    int64
	List       bool
	Query      []string
	Quiet      bool
	Handler    transport.Handler
}

func (r Route) Pattern() string { return r.Method + " " + r.Path }

func (r Route) Changes() bool { return r.Method != http.MethodGet }

func (r Route) check() error {
	inOrganization := strings.Contains(r.Path, "/{org}")
	switch {
	case r.Access < Everyone || r.Access > FetchingAgent:
		return fmt.Errorf("route %s has no access rule", r.Pattern())
	case r.Access > Member:
		if r.Needs != "" || r.Action != "" || r.Recent || r.New || inOrganization || (r.Access == FetchingAgent) == r.Changes() {
			return fmt.Errorf("route %s of agents asks for something that only people have", r.Pattern())
		}
	case (r.Access == Member) != inOrganization || (r.Access == Member) != (r.Needs != ""):
		return fmt.Errorf("route %s does not say which right it needs in which organization", r.Pattern())
	case r.Action != "" && !r.Changes(), r.Action == "" && r.Changes() && r.Access >= SignedIn:
		return fmt.Errorf("route %s changes something without an audit action, or names one without a change", r.Pattern())
	case r.Recent && r.Access < SignedIn, r.New && !r.Recent, r.Access == Everyone && r.Changes():
		return fmt.Errorf("route %s asks for too little", r.Pattern())
	}
	return nil
}

type Options struct {
	Log            *slog.Logger
	Durations      *prometheus.HistogramVec
	TrustedProxies []netip.Prefix
	PublicURL      string
	Pool           *pgxpool.Pool
	Agents         *channel.Service
	Now            func() time.Time
}

type Router struct {
	Options
	routes        []Route
	quiet         map[string]bool
	mux           *http.ServeMux
	limiter       *ratelimit.Limiter
	refusals      *ratelimit.Limiter
	actors        *ratelimit.Limiter
	organizations *ratelimit.Limiter
	sessions      *sessions.Store
	keys          *apikeys.Service
}

const unmatched = "/"

var redirect = reflect.TypeOf(http.RedirectHandler("/", http.StatusFound))

func New(routes []Route, options Options) (*Router, error) {
	rt := &Router{
		Options: options, routes: routes, quiet: map[string]bool{}, mux: http.NewServeMux(),
		limiter: ratelimit.New(perSecond, burst), refusals: ratelimit.New(refusalsPerSecond, refusalBurst),
		actors: ratelimit.New(ofActor, actorBurst), organizations: ratelimit.New(ofOrg, orgBurst),
		sessions: sessions.NewStore(options.Pool), keys: apikeys.New(options.Pool),
	}
	if rt.Now == nil {
		rt.Now = time.Now
	}
	rt.mux.HandleFunc(unmatched, func(w http.ResponseWriter, r *http.Request) { rt.fail(w, r, problem.NoSuchRoute()) })
	for _, route := range routes {
		if err := route.check(); err != nil {
			return nil, err
		}
		rt.quiet[route.Pattern()] = route.Quiet
		rt.mux.HandleFunc(route.Pattern(), func(w http.ResponseWriter, r *http.Request) {
			if err := rt.guard(route, w, r); err != nil {
				rt.fail(w, r, err)
			}
		})
	}
	return rt, nil
}

func (rt *Router) Routes() []Route { return slices.Clone(rt.routes) }

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	info := reqctx.Info{RequestID: strings.ToLower(rand.Text()), ClientIP: rt.clientIP(r), Browser: browserOf(r)}
	r = r.WithContext(reqctx.With(r.Context(), info))
	answer := &response{ResponseWriter: w}
	answer.Header().Set("X-Request-Id", info.RequestID)
	defer func() {
		cause, started := recover(), answer.status != 0
		if cause != nil {
			rt.Log.ErrorContext(r.Context(), "handler panicked", "request_id", info.RequestID, "panic", fmt.Sprintf("%T", cause), "stack", callers())
			if !started {
				rt.fail(answer, r, errors.New("panic"))
			}
		}
		if answer.status == 0 {
			answer.WriteHeader(http.StatusOK)
		}
		rt.record(r, answer, info, time.Since(start))
		if cause != nil && started {
			panic(http.ErrAbortHandler)
		}
	}()
	if wait, ok := rt.limiter.Allow(ratelimit.ClientKey(info.ClientIP), rt.Now()); !ok {
		rt.fail(answer, r, problem.TooMany(wait))
		return
	}
	if sendsSecret(r) && !rt.overHTTPS(r) {
		rt.fail(answer, r, httpsRequired())
		return
	}
	if handler, _ := rt.mux.Handler(r); reflect.TypeOf(handler) == redirect {
		rt.fail(answer, r, problem.NoSuchRoute())
		return
	}
	rt.mux.ServeHTTP(answer, r)
}

func callers() []string {
	counters := make([]uintptr, 32)
	frames := runtime.CallersFrames(counters[:runtime.Callers(3, counters)])
	var stack []string
	for {
		frame, more := frames.Next()
		stack = append(stack, frame.Function+":"+strconv.Itoa(frame.Line))
		if !more {
			return stack
		}
	}
}

func (rt *Router) fail(w http.ResponseWriter, r *http.Request, err error) {
	transport.WriteProblem(w, r, rt.Log.With("request_id", reqctx.From(r.Context()).RequestID), err)
}

func (rt *Router) record(r *http.Request, answer *response, info reqctx.Info, elapsed time.Duration) {
	route := r.Pattern
	if route == unmatched || route == "" {
		route = "unmatched"
	}
	method := r.Method
	if !slices.Contains([]string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}, method) {
		method = "other"
	}
	rt.Durations.WithLabelValues(method, route, strconv.Itoa(answer.status)).Observe(elapsed.Seconds())
	if rt.quiet[route] && answer.status < 400 {
		return
	}
	rt.Log.InfoContext(r.Context(), "request",
		"request_id", info.RequestID, "method", method, "route", route, "status", answer.status,
		"bytes", answer.bytes, "duration_ms", elapsed.Milliseconds(), "client_ip", info.ClientIP.String())
}

func peer(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	return ip.Unmap().WithZone("")
}

func (rt *Router) clientIP(r *http.Request) netip.Addr {
	ip := peer(r)
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, hop := range slices.Backward(forwarded) {
		if !rt.trusts(ip) {
			break
		}
		next, err := netip.ParseAddr(strings.TrimSpace(hop))
		if err != nil || next.Zone() != "" {
			break
		}
		ip = next.Unmap()
	}
	return ip
}
