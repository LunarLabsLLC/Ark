package instance

import (
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LunarLabsLLC/Ark/backend/internal/audit"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/account"
	"github.com/LunarLabsLLC/Ark/backend/internal/identity/providers"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

const maxBody = 16 << 10

type System struct {
	Version         string `json:"version"`
	PublicURL       string `json:"public_url"`
	DatabaseVersion string `json:"database_version"`
	SecretKeySource string `json:"secret_key_source"`
}

type handlers struct {
	pool          *pgxpool.Pool
	organizations *tenancy.Service
	providers     *providers.Store
	system        System
}

func Routes(pool *pgxpool.Pool, organizations *tenancy.Service, store *providers.Store, system System) []router.Route {
	h := handlers{pool, organizations, store, system}
	routes := []router.Route{
		{Method: http.MethodGet, Path: "/organizations", List: true, Handler: transport.Show(h.everyOrganization)},
		{Method: http.MethodPost, Path: "/organizations", Action: "organization.create", MaxBody: maxBody, Handler: transport.Change(http.StatusCreated, h.createOrganization)},
		{Method: http.MethodGet, Path: "/users", List: true, Handler: transport.Show(h.users)},
		{Method: http.MethodGet, Path: "/sign-in-providers", Handler: transport.Show(h.listProviders)},
		{Method: http.MethodPost, Path: "/sign-in-providers", Recent: true, Action: "sign_in_provider.create", MaxBody: maxBody, Handler: transport.Change(http.StatusCreated, h.createProvider)},
		{Method: http.MethodPatch, Path: "/sign-in-providers/{provider}", Recent: true, Action: "sign_in_provider.update", MaxBody: maxBody, Handler: transport.Change(http.StatusOK, h.updateProvider)},
		{Method: http.MethodDelete, Path: "/sign-in-providers/{provider}", Recent: true, Action: "sign_in_provider.delete", Handler: transport.Do(h.deleteProvider)},
		{Method: http.MethodPost, Path: "/sign-in-providers/{provider}/test", Recent: true, Action: "sign_in_provider.test", Handler: transport.Do(h.testProvider)},
		{Method: http.MethodGet, Path: "/system", Handler: transport.Show(h.showSystem)},
		{Method: http.MethodGet, Path: "/audit-events", List: true, Query: audit.FilterNames, Handler: transport.Show(h.events)},
	}
	for i := range routes {
		routes[i].Path, routes[i].Access = "/api/v1/admin"+routes[i].Path, router.InstanceAdministrator
	}
	return routes
}

func (h handlers) everyOrganization(rq *transport.Request) (paging.List[tenancy.Summary], error) {
	return h.organizations.Every(rq.Context(), rq.Page)
}

type named struct {
	Name string `json:"name"`
}

func (h handlers) createOrganization(rq *transport.Request, body named) (tenancy.Organization, error) {
	return h.organizations.Create(rq.Context(), rq.Principal(), body.Name)
}

func (h handlers) users(rq *transport.Request) (paging.List[account.Listed], error) {
	return account.List(rq.Context(), h.pool, rq.Page)
}

func (h handlers) listProviders(rq *transport.Request) (paging.Whole[providers.Provider], error) {
	return h.providers.List(rq.Context())
}

func (h handlers) createProvider(rq *transport.Request, body providers.NewProvider) (providers.Provider, error) {
	return h.providers.Create(rq.Context(), rq.Principal(), body)
}

func (h handlers) updateProvider(rq *transport.Request, body providers.Change) (providers.Provider, error) {
	return h.providers.Update(rq.Context(), rq.Principal(), rq.PathValue("provider"), body)
}

func (h handlers) deleteProvider(rq *transport.Request) error {
	return h.providers.Delete(rq.Context(), rq.Principal(), rq.PathValue("provider"))
}

func (h handlers) testProvider(rq *transport.Request) error {
	return h.providers.Test(rq.Context(), rq.Principal(), rq.PathValue("provider"))
}

func (h handlers) showSystem(rq *transport.Request) (System, error) {
	system := h.system
	err := h.pool.QueryRow(rq.Context(), `SHOW server_version`).Scan(&system.DatabaseVersion)
	return system, fault.Wrap("read the version of the database", err)
}

func (h handlers) events(rq *transport.Request) (paging.List[audit.Event], error) {
	filter, err := audit.ReadFilter(rq.URL.Query().Get)
	if err != nil {
		return paging.List[audit.Event]{}, err
	}
	return audit.List(rq.Context(), h.pool, "", filter, rq.Page)
}
