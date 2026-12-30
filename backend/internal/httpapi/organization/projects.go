package organization

import (
	"net/http"

	"github.com/LunarLabsLLC/Ark/backend/internal/access"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
)

func (h handlers) projects() []router.Route {
	every := list("/projects", authz.ProjectRead, transport.Show(h.listProjects))
	every.AnyProject = true
	return []router.Route{
		every,
		change(http.MethodPost, "/projects", authz.ProjectCreate, "project.create", transport.Change(http.StatusCreated, h.createProject)),
		show("/projects/{project}", authz.ProjectRead, transport.Show(h.project)),
		change(http.MethodPatch, "/projects/{project}", authz.ProjectUpdate, "project.update", transport.Change(http.StatusOK, h.updateProject)),
		sensitive(http.MethodDelete, "/projects/{project}", authz.ProjectDelete, "project.delete", transport.Do(h.deleteProject)),
		list("/projects/{project}/access", authz.ProjectGrant, page(h.access.ProjectAccess)),
		sensitive(http.MethodPut, "/projects/{project}/access", authz.ProjectGrant, "project_access.set", transport.Change(http.StatusOK, h.setProjectAccess)),
		sensitive(http.MethodDelete, "/projects/{project}/access/{access}", authz.ProjectGrant, "project_access.delete", remove("access", h.access.EndProjectAccess)),
	}
}

func (h handlers) listProjects(rq *transport.Request) (paging.List[access.Project], error) {
	only := ""
	if key := rq.Principal().APIKey; key != nil {
		only = key.ProjectID
	}
	return h.access.Projects(rq.Context(), rq.Grant, only, rq.Page)
}

func (h handlers) project(rq *transport.Request) (access.Project, error) {
	return h.access.Project(rq.Context(), rq.Grant)
}

type newProject struct {
	Slug string `json:"slug"`
	access.Label
}

func (h handlers) createProject(rq *transport.Request, body newProject) (access.Project, error) {
	return h.access.CreateProject(rq.Context(), rq.Grant, body.Slug, body.Label)
}

func (h handlers) updateProject(rq *transport.Request, label access.Label) (access.Project, error) {
	return h.access.UpdateProject(rq.Context(), rq.Grant, label)
}

func (h handlers) deleteProject(rq *transport.Request) error {
	return h.access.DeleteProject(rq.Context(), rq.Grant)
}

type givenAccess struct {
	Holder struct {
		Type access.HolderType `json:"type"`
		ID   string            `json:"id"`
	} `json:"holder"`
	RoleID string `json:"role_id"`
}

func (h handlers) setProjectAccess(rq *transport.Request, body givenAccess) (access.ProjectAccess, error) {
	return h.access.SetProjectAccess(rq.Context(), rq.Grant, access.Holder{Type: body.Holder.Type, ID: body.Holder.ID}, body.RoleID)
}
