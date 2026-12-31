package agentlink

import (
	"net/http"
	"strconv"

	"github.com/LunarLabsLLC/Ark/backend/internal/agents/channel"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/packages/contracts/agentapi"
)

const smallBody = 8 << 10

func Routes(agents *channel.Service) []router.Route {
	return []router.Route{
		{Method: http.MethodPost, Path: agentapi.Enroll, Access: router.EnrollingAgent, MaxBody: smallBody, Handler: transport.Change(http.StatusOK,
			func(rq *transport.Request, body agentapi.Enrollment) (agentapi.Enrolled, error) {
				return agents.Enroll(rq.Context(), body)
			})},
		{Method: http.MethodPost, Path: agentapi.Renew, Access: router.Agent, MaxBody: smallBody, Handler: transport.Change(http.StatusOK,
			func(rq *transport.Request, body agentapi.Renewal) (agentapi.Renewed, error) {
				return agents.Renew(rq.Context(), rq.Machine, body)
			})},
		{Method: http.MethodPost, Path: agentapi.Reports, Access: router.Agent, MaxBody: agentapi.LargestBody, Quiet: true, Handler: transport.Change(http.StatusOK,
			func(rq *transport.Request, body agentapi.Batch) (agentapi.Received, error) {
				return agents.Report(rq.Context(), rq.Machine, body)
			})},
		{Method: http.MethodGet, Path: agentapi.Orders, Access: router.FetchingAgent, Query: []string{"after"}, Quiet: true, Handler: transport.Show(
			func(rq *transport.Request) (agentapi.OrderList, error) {
				after, err := strconv.ParseInt(rq.URL.Query().Get("after"), 10, 64)
				if err != nil || after < 0 {
					return agentapi.OrderList{}, problem.InvalidField("after", "must be the number of the last order on the disk of the machine, or 0")
				}
				return agents.Orders(rq.Context(), rq.Machine, after)
			})},
	}
}
