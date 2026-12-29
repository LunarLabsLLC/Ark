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

	"github.com/prometheus/client_golang/prometheus"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/ratelimit"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
)

type Access int

const Everyone Access = 1

type Route struct {
	Method  string
	Path    string
	Access  Access
	MaxBody int64
	List    bool
	Query   []string
	Quiet   bool
	Handler transport.Handler
}

func (r Route) Pattern() string { return r.Method + " " + r.Path }

type Options struct {
	Log            *slog.Logger
	Durations      *prometheus.HistogramVec
	TrustedProxies []netip.Prefix
}

type Router struct {
	Options
	routes  []Route
	quiet   map[string]bool
	mux     *http.ServeMux
	limiter *ratelimit.Limiter
}

const unmatched = "/"

var redirect = reflect.TypeOf(http.RedirectHandler("/", http.StatusFound))

func New(routes []Route, options Options) (*Router, error) {
	rt := &Router{Options: options, routes: routes, quiet: map[string]bool{}, mux: http.NewServeMux(), limiter: ratelimit.New(perSecond, burst)}
	rt.mux.HandleFunc(unmatched, func(w http.ResponseWriter, r *http.Request) { rt.fail(w, r, problem.NoSuchRoute()) })
	for _, route := range routes {
		if route.Access != Everyone {
			return nil, fmt.Errorf("route %s has no access rule", route.Pattern())
		}
		rt.quiet[route.Pattern()] = route.Quiet
		rt.mux.HandleFunc(route.Pattern(), func(w http.ResponseWriter, r *http.Request) {
			if err := serve(route, w, r); err != nil {
				rt.fail(w, r, err)
			}
		})
	}
	return rt, nil
}

func (rt *Router) Routes() []Route { return slices.Clone(rt.routes) }

func serve(route Route, w http.ResponseWriter, r *http.Request) error {
	rq := &transport.Request{Request: declaredInput(route, r), W: w}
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

func (rt *Router) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	info := reqctx.Info{RequestID: strings.ToLower(rand.Text()), ClientIP: rt.clientIP(r)}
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
	if wait, ok := rt.limiter.Allow(ratelimit.ClientKey(info.ClientIP), start); !ok {
		answer.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		rt.fail(answer, r, problem.New(http.StatusTooManyRequests, "rate_limited", "Too many requests. Wait and try again."))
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

func (rt *Router) clientIP(r *http.Request) netip.Addr {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}
	ip = ip.Unmap().WithZone("")
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for _, hop := range slices.Backward(forwarded) {
		if !slices.ContainsFunc(rt.TrustedProxies, func(p netip.Prefix) bool { return p.Contains(ip) }) {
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
