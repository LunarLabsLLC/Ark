package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/packages/contracts"
)

const readyTimeout = 3 * time.Second

type health struct {
	Status string `json:"status"`
}

func Routes(ready func(context.Context) error, web transport.Handler) []router.Route {
	return []router.Route{
		{Method: http.MethodGet, Path: "/healthz", Access: router.Everyone, Quiet: true, Handler: healthy},
		{Method: http.MethodGet, Path: "/readyz", Access: router.Everyone, Quiet: true, Handler: func(rq *transport.Request) error {
			ctx, cancel := context.WithTimeout(rq.Context(), readyTimeout)
			defer cancel()
			if ready(ctx) != nil {
				return problem.New(http.StatusServiceUnavailable, "not_ready", "The database does not answer.")
			}
			return healthy(rq)
		}},
		{Method: http.MethodGet, Path: "/api/v1/openapi.yaml", Access: router.Everyone, Handler: openAPI},
		{Method: http.MethodGet, Path: "/{path...}", Access: router.Everyone, Handler: web},
	}
}

func MetricsRoutes(reg *prometheus.Registry) []router.Route {
	metrics := promhttp.HandlerFor(reg, promhttp.HandlerOpts{Registry: reg})
	return []router.Route{
		{Method: http.MethodGet, Path: "/metrics", Access: router.Everyone, Quiet: true, Handler: func(rq *transport.Request) error {
			metrics.ServeHTTP(rq.W, rq.Request)
			return nil
		}},
	}
}

func healthy(rq *transport.Request) error {
	return rq.JSON(http.StatusOK, health{Status: "ok"})
}

func openAPI(rq *transport.Request) error {
	rq.W.Header().Set("Content-Type", "application/yaml")
	_, err := rq.W.Write(contracts.OpenAPI)
	return err
}
