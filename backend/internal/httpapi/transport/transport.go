package transport

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
)

type Page struct {
	Limit  int
	Cursor string
}

type Request struct {
	*http.Request
	W    http.ResponseWriter
	Page Page
}

type Handler func(rq *Request) error

func (rq *Request) JSON(status int, body any) error {
	rq.W.Header().Set("Content-Type", "application/json")
	rq.W.WriteHeader(status)
	return json.NewEncoder(rq.W).Encode(body)
}

type problemBody struct {
	Title     string          `json:"title"`
	Status    int             `json:"status"`
	Code      string          `json:"code"`
	Detail    string          `json:"detail"`
	RequestID string          `json:"request_id"`
	Errors    []problem.Field `json:"errors,omitempty"`
}

func WriteProblem(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	p := explain(r, log, err)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(problemBody{
		Title: http.StatusText(p.Status), Status: p.Status, Code: p.Code, Detail: p.Detail,
		RequestID: reqctx.From(r.Context()).RequestID, Errors: p.Fields,
	})
}

func BodyTooLarge() *problem.Error {
	return problem.New(http.StatusRequestEntityTooLarge, "body_too_large", "The request body is larger than this path accepts.")
}

func explain(r *http.Request, log *slog.Logger, err error) *problem.Error {
	if p, known := errors.AsType[*problem.Error](err); known {
		return p
	}
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return BodyTooLarge()
	}
	if r.Context().Err() != nil {
		log.InfoContext(r.Context(), "client went away", "cause", fault.Describe(err))
		return problem.New(499, "client_closed_request", "The client closed the connection.")
	}
	log.ErrorContext(r.Context(), "request failed", "cause", fault.Describe(err))
	return problem.New(http.StatusInternalServerError, "internal_error", "Something went wrong on the server. Quote the request ID when you report this.")
}
