package organization

import (
	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/router"
	"github.com/LunarLabsLLC/Ark/backend/internal/httpapi/transport"
	"github.com/LunarLabsLLC/Ark/backend/internal/jobs"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
)

func (h handlers) work() []router.Route {
	every := list("/jobs", authz.BackupRead, transport.Show(h.everyJob))
	every.Query = []string{"open"}
	return []router.Route{every, show("/jobs/{job}", authz.BackupRead, transport.Show(h.job))}
}

func (h handlers) everyJob(rq *transport.Request) (paging.List[jobs.Job], error) {
	open, err := flag(rq, "open")
	if err != nil {
		return paging.List[jobs.Job]{}, err
	}
	return jobs.List(rq.Context(), h.pool, rq.Grant, open, rq.Page)
}

func (h handlers) job(rq *transport.Request) (jobs.Job, error) {
	return jobs.Find(rq.Context(), h.pool, rq.Grant, rq.PathValue("job"))
}
