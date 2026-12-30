package router

import (
	"net/http"
	"strconv"

	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
)

const (
	perSecond    = 100
	burst        = 400
	ofActor      = 30
	actorBurst   = 300
	ofOrg        = 50
	orgBurst     = 500
	defaultItems = 50
	mostItems    = 200
)

func limitBody(rq *transport.Request, most int64) error {
	if rq.ContentLength > most || most == 0 && rq.ContentLength != 0 {
		return transport.BodyTooLarge()
	}
	rq.Body = http.MaxBytesReader(rq.W, rq.Body, most)
	return nil
}

func readPage(rq *transport.Request) error {
	query := rq.URL.Query()
	rq.Page = paging.Page{Limit: defaultItems, Cursor: query.Get("cursor")}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > mostItems {
			return problem.InvalidField("limit", "must be a whole number from 1 to "+strconv.Itoa(mostItems))
		}
		rq.Page.Limit = limit
	}
	return nil
}
