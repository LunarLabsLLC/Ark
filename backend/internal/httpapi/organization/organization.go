package organization

import (
	"context"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/access"
	"github.com/LunarLabsLLC/Ark/backend/internal/agents/registry"
	"github.com/LunarLabsLLC/Ark/backend/internal/apikeys"
	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories"
	"github.com/LunarLabsLLC/Ark/backend/internal/repositories/kit"
	"github.com/LunarLabsLLC/Ark/backend/internal/storages"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const (
	root    = "/api/v1/orgs/{org}"
	maxBody = 16 << 10
)

type handlers struct {
	pool          *pgxpool.Pool
	organizations *tenancy.Service
	access        *access.Service
	keys          *apikeys.Service
	storages      *storages.Service
	kits          *kit.Service
	repositories  *repositories.Service
	agents        *registry.Service
	publicURL     string
}

func Routes(pool *pgxpool.Pool, organizations *tenancy.Service, places *storages.Service, kits *kit.Service, backups *repositories.Service, agents *registry.Service,
	publicURL string) []router.Route {
	h := handlers{
		pool: pool, organizations: organizations, access: access.New(pool), keys: apikeys.New(pool), storages: places, kits: kits, repositories: backups, agents: agents, publicURL: publicURL,
	}
	routes := []router.Route{
		show("", authz.OrgRead, transport.Show(h.show)),
		change(http.MethodPatch, "", authz.OrgUpdate, "organization.update", transport.Change(http.StatusOK, h.rename)),
		sensitive(http.MethodPut, "/two-step", authz.MemberManage, "organization.two_step_change", transport.Change(http.StatusOK, h.requireTwoStep)),
		sensitive(http.MethodDelete, "/membership", authz.OrgRead, "member.leave", transport.Do(h.leave)),
		filtered(list("/audit-events", authz.AuditRead, transport.Show(h.events))),
	}
	return slices.Concat(routes, h.people(), h.projects(), h.machines(), h.placesToStore(), h.placesForBackups(), h.work(), h.enrolledMachines())
}

func show(path string, needs authz.Permission, handler transport.Handler) router.Route {
	return router.Route{Method: http.MethodGet, Path: root + path, Access: router.Member, Needs: needs, Handler: handler}
}

func list(path string, needs authz.Permission, handler transport.Handler) router.Route {
	route := show(path, needs, handler)
	route.List = true
	return route
}

func filtered(route router.Route) router.Route {
	route.Query = audit.FilterNames
	return route
}

func flag(rq *transport.Request, name string) (bool, error) {
	value := rq.URL.Query().Get(name)
	if value != "" && value != "true" && value != "false" {
		return false, problem.InvalidField(name, "must be true or false")
	}
	return value == "true", nil
}

func change(method, path string, needs authz.Permission, action string, handler transport.Handler) router.Route {
	route := router.Route{Method: method, Path: root + path, Access: router.Member, Needs: needs, Action: action, Handler: handler}
	if method != http.MethodDelete {
		route.MaxBody = maxBody
	}
	return route
}

func sensitive(method, path string, needs authz.Permission, action string, handler transport.Handler) router.Route {
	route := change(method, path, needs, action, handler)
	route.Recent = true
	return route
}

func page[T any](read func(context.Context, authz.Grant, paging.Page) (paging.List[T], error)) transport.Handler {
	return transport.Show(func(rq *transport.Request) (paging.List[T], error) { return read(rq.Context(), rq.Grant, rq.Page) })
}

func remove(path string, change func(context.Context, authz.Grant, string) error) transport.Handler {
	return transport.Do(func(rq *transport.Request) error { return change(rq.Context(), rq.Grant, rq.PathValue(path)) })
}

func (h handlers) show(rq *transport.Request) (tenancy.Organization, error) {
	return h.organizations.Organization(rq.Context(), rq.Grant)
}

type named struct {
	Name string `json:"name"`
}

func (h handlers) rename(rq *transport.Request, body named) (tenancy.Organization, error) {
	return h.organizations.Rename(rq.Context(), rq.Grant, body.Name)
}

type twoStepRequirement struct {
	Required bool `json:"required"`
}

func (h handlers) requireTwoStep(rq *transport.Request, body twoStepRequirement) (tenancy.Organization, error) {
	return h.organizations.RequireTwoStep(rq.Context(), rq.Grant, body.Required)
}

func (h handlers) leave(rq *transport.Request) error {
	return h.organizations.Leave(rq.Context(), rq.Grant)
}

func (h handlers) events(rq *transport.Request) (paging.List[audit.Event], error) {
	filter, err := audit.ReadFilter(rq.URL.Query().Get)
	if err != nil {
		return paging.List[audit.Event]{}, err
	}
	return audit.List(rq.Context(), h.pool, rq.Grant.OrgID, filter, rq.Page)
}
