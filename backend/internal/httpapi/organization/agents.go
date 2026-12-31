package organization

import (
	"net/http"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/registry"
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
)

const (
	everyAgent = "/projects/{project}/agents"
	oneAgent   = everyAgent + "/{agent}"
)

func (h handlers) enrolledMachines() []router.Route {
	return []router.Route{
		list(everyAgent, authz.BackupRead, page(h.agents.List)),
		sensitive(http.MethodPost, everyAgent, authz.AgentManage, "agent.create", transport.Change(http.StatusCreated, h.createAgent)),
		show(oneAgent, authz.BackupRead, transport.Show(h.agent)),
		accepting(0, sensitive(http.MethodPost, oneAgent+"/enrollments", authz.AgentManage, "agent.token", h.offerToken)),
		sensitive(http.MethodPost, oneAgent+"/confirmation", authz.AgentManage, "agent.confirm", transport.Change(http.StatusOK, h.confirmAgent)),
		accepting(0, sensitive(http.MethodPost, oneAgent+"/revocation", authz.AgentManage, "agent.revoke", transport.Show(h.revokeAgent))),
		accepting(0, sensitive(http.MethodPost, oneAgent+"/inventory-scans", authz.AgentManage, "agent.scan", h.scanAgent)),
		list(oneAgent+"/orders", authz.BackupRead, transport.Show(h.agentOrders)),
	}
}

func (h handlers) createAgent(rq *transport.Request, body named) (registry.Detail, error) {
	return h.agents.Create(rq.Context(), rq.Grant, body.Name)
}

func (h handlers) agent(rq *transport.Request) (registry.Detail, error) {
	return h.agents.Find(rq.Context(), rq.Grant, rq.PathValue("agent"))
}

func (h handlers) offerToken(rq *transport.Request) error {
	offer, err := h.agents.Offer(rq.Context(), rq.Grant, rq.PathValue("agent"))
	return transport.Answer(rq, http.StatusCreated, offer, err)
}

type shownFingerprint struct {
	Fingerprint string `json:"fingerprint"`
}

func (h handlers) confirmAgent(rq *transport.Request, body shownFingerprint) (registry.Detail, error) {
	return h.agents.Confirm(rq.Context(), rq.Grant, rq.PathValue("agent"), body.Fingerprint)
}

func (h handlers) revokeAgent(rq *transport.Request) (registry.Detail, error) {
	return h.agents.Revoke(rq.Context(), rq.Grant, rq.PathValue("agent"))
}

func (h handlers) scanAgent(rq *transport.Request) error {
	order, err := h.agents.Scan(rq.Context(), rq.Grant, rq.PathValue("agent"))
	return transport.Answer(rq, http.StatusAccepted, order, err)
}

func (h handlers) agentOrders(rq *transport.Request) (paging.List[registry.Order], error) {
	return h.agents.Orders(rq.Context(), rq.Grant, rq.PathValue("agent"), rq.Page)
}
