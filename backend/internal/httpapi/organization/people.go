package organization

import (
	"net/http"

	"github.com/LunarLabsLLC/Ark/backend/internal/access"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/tenancy"
)

func (h handlers) people() []router.Route {
	return []router.Route{
		show("/roles", authz.MemberRead, transport.Show(h.roles)),
		sensitive(http.MethodPost, "/roles", authz.RoleManage, "role.create", transport.Change(http.StatusCreated, h.createRole)),
		sensitive(http.MethodPut, "/roles/{role}", authz.RoleManage, "role.update", transport.Change(http.StatusOK, h.updateRole)),
		sensitive(http.MethodDelete, "/roles/{role}", authz.RoleManage, "role.delete", remove("role", h.organizations.DeleteRole)),

		list("/members", authz.MemberRead, page(h.organizations.Members)),
		sensitive(http.MethodPatch, "/members/{member}", authz.MemberManage, "member.update", transport.Change(http.StatusOK, h.setMemberRole)),
		sensitive(http.MethodDelete, "/members/{member}", authz.MemberManage, "member.remove", remove("member", h.organizations.RemoveMember)),

		list("/invitations", authz.MemberManage, page(h.organizations.Invitations)),
		sensitive(http.MethodPost, "/invitations", authz.MemberManage, "invitation.create", transport.Change(http.StatusCreated, h.invite)),
		sensitive(http.MethodDelete, "/invitations/{invitation}", authz.MemberManage, "invitation.revoke", remove("invitation", h.organizations.RevokeInvitation)),

		list("/teams", authz.MemberRead, page(h.access.Teams)),
		sensitive(http.MethodPost, "/teams", authz.TeamManage, "team.create", transport.Change(http.StatusCreated, h.createTeam)),
		sensitive(http.MethodPatch, "/teams/{team}", authz.TeamManage, "team.update", transport.Change(http.StatusOK, h.updateTeam)),
		sensitive(http.MethodDelete, "/teams/{team}", authz.TeamManage, "team.delete", remove("team", h.access.DeleteTeam)),
		list("/teams/{team}/members", authz.MemberRead, transport.Show(h.teamMembers)),
		sensitive(http.MethodPost, "/teams/{team}/members", authz.TeamManage, "team.member_add", transport.DoWith(h.addToTeam)),
		sensitive(http.MethodDelete, "/teams/{team}/members/{member}", authz.TeamManage, "team.member_remove", transport.Do(h.removeFromTeam)),
	}
}

func (h handlers) roles(rq *transport.Request) (paging.Whole[tenancy.Role], error) {
	return h.organizations.Roles(rq.Context(), rq.Grant)
}

func (h handlers) createRole(rq *transport.Request, terms tenancy.RoleTerms) (tenancy.Role, error) {
	return h.organizations.CreateRole(rq.Context(), rq.Grant, terms)
}

func (h handlers) updateRole(rq *transport.Request, terms tenancy.RoleTerms) (tenancy.Role, error) {
	return h.organizations.UpdateRole(rq.Context(), rq.Grant, rq.PathValue("role"), terms)
}

type givenRole struct {
	RoleID string `json:"role_id"`
}

func (h handlers) setMemberRole(rq *transport.Request, body givenRole) (tenancy.Member, error) {
	return h.organizations.SetMemberRole(rq.Context(), rq.Grant, rq.PathValue("member"), body.RoleID)
}

type newInvitation struct {
	Email  string `json:"email"`
	RoleID string `json:"role_id"`
}

type madeInvitation struct {
	tenancy.Invitation
	Link string `json:"link"`
}

func (h handlers) invite(rq *transport.Request, body newInvitation) (madeInvitation, error) {
	made, held, err := h.organizations.Invite(rq.Context(), rq.Grant, body.Email, body.RoleID)
	return madeInvitation{Invitation: made, Link: h.publicURL + "/invite#" + held.Reveal()}, err
}

func (h handlers) createTeam(rq *transport.Request, label access.Label) (access.Team, error) {
	return h.access.CreateTeam(rq.Context(), rq.Grant, label)
}

func (h handlers) updateTeam(rq *transport.Request, label access.Label) (access.Team, error) {
	return h.access.UpdateTeam(rq.Context(), rq.Grant, rq.PathValue("team"), label)
}

func (h handlers) teamMembers(rq *transport.Request) (paging.List[access.TeamMember], error) {
	return h.access.TeamMembers(rq.Context(), rq.Grant, rq.PathValue("team"), rq.Page)
}

type addedMember struct {
	UserID string `json:"user_id"`
}

func (h handlers) addToTeam(rq *transport.Request, body addedMember) error {
	return h.access.AddToTeam(rq.Context(), rq.Grant, rq.PathValue("team"), body.UserID)
}

func (h handlers) removeFromTeam(rq *transport.Request) error {
	return h.access.RemoveFromTeam(rq.Context(), rq.Grant, rq.PathValue("team"), rq.PathValue("member"))
}
