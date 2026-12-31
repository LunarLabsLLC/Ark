package transport

import (
	"bytes"
	"encoding"
	"encoding/json"
	"errors"
	"io"
	"iter"
	"log/slog"
	"maps"
	"mime"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/LunarLabsLLC/Ark/backend/internal/authz"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/fault"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/paging"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/reqctx"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

type Request struct {
	*http.Request
	W       http.ResponseWriter
	Page    paging.Page
	Session secret.Secret
	Attempt secret.Secret
	Grant   authz.Grant
	Machine authz.Machine
}

type Handler func(rq *Request) error

func (rq *Request) Principal() authz.Principal {
	principal, _ := authz.PrincipalFrom(rq.Context())
	return principal
}

func (rq *Request) JSON(status int, body any) error {
	rq.W.Header().Set("Content-Type", "application/json")
	rq.W.WriteHeader(status)
	return json.NewEncoder(rq.W).Encode(body)
}

func (rq *Request) NoContent() error {
	rq.W.WriteHeader(http.StatusNoContent)
	return nil
}

func Answer[T any](rq *Request, status int, body T, err error) error {
	if err != nil {
		return err
	}
	return rq.JSON(status, body)
}

func (rq *Request) Done(err error) error {
	if err != nil {
		return err
	}
	return rq.NoContent()
}

func Decode[T any](rq *Request) (into T, err error) {
	into, sent, err := parse[T](rq)
	if err != nil {
		return into, err
	}
	return into, requireFields(reflect.TypeFor[T](), sent)
}

func DecodeIncomplete[T any](rq *Request) (T, error) {
	into, _, err := parse[T](rq)
	return into, err
}

func invalidBody() error {
	return problem.New(http.StatusBadRequest, "invalid_body", "The body is not the JSON object that this path expects.")
}

func namedFields(body reflect.Type) iter.Seq2[string, reflect.StructField] {
	return func(yield func(string, reflect.StructField) bool) {
		for _, field := range reflect.VisibleFields(body) {
			if name, _, _ := strings.Cut(field.Tag.Get("json"), ","); name != "" && !yield(name, field) {
				return
			}
		}
	}
}

func requireFields(body reflect.Type, sent map[string]json.RawMessage) error {
	var fields validate.Fields
	findMissing(&fields, "", body, sent)
	return fields.Err()
}

func findMissing(fields *validate.Fields, of string, body reflect.Type, sent map[string]json.RawMessage) {
	for name, field := range namedFields(body) {
		value, present := sent[name]
		optional := strings.HasSuffix(field.Tag.Get("json"), ",omitzero")
		switch {
		case !present && !optional:
			fields.Add(of+name, "is missing")
		case string(value) == "null" && (optional || field.Type.Kind() != reflect.Pointer):
			fields.Add(of+name, "must not be null")
		case present && field.Type.Kind() == reflect.Struct && !readsItself(field.Type):
			inner, _ := readObject(value, field.Type)
			findMissing(fields, of+name+".", field.Type, inner)
		}
	}
}

func readsItself(into reflect.Type) bool {
	at := reflect.PointerTo(into)
	return at.Implements(reflect.TypeFor[json.Unmarshaler]()) || at.Implements(reflect.TypeFor[encoding.TextUnmarshaler]())
}

func readObject(raw json.RawMessage, body reflect.Type) (sent map[string]json.RawMessage, exact bool) {
	known := maps.Collect(namedFields(body))
	object := json.NewDecoder(bytes.NewReader(raw))
	if start, err := object.Token(); err != nil || start != json.Delim('{') {
		return nil, false
	}
	sent = map[string]json.RawMessage{}
	for object.More() {
		key, err := object.Token()
		if err != nil {
			return nil, false
		}
		name, _ := key.(string)
		field, expected := known[name]
		_, repeated := sent[name]
		var value json.RawMessage
		if !expected || repeated || object.Decode(&value) != nil || !namesExactly(value, field.Type) {
			return nil, false
		}
		sent[name] = value
	}
	return sent, true
}

func namesExactly(value json.RawMessage, into reflect.Type) bool {
	for into.Kind() == reflect.Pointer {
		into = into.Elem()
	}
	if readsItself(into) || string(value) == "null" {
		return true
	}
	switch into.Kind() {
	case reflect.Struct:
		_, exact := readObject(value, into)
		return exact
	case reflect.Slice:
		var items []json.RawMessage
		return json.Unmarshal(value, &items) == nil && !slices.ContainsFunc(items, func(item json.RawMessage) bool { return !namesExactly(item, into.Elem()) })
	}
	return true
}

func parse[T any](rq *Request) (into T, sent map[string]json.RawMessage, err error) {
	if kind, _, err := mime.ParseMediaType(rq.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		return into, nil, problem.New(http.StatusUnsupportedMediaType, "json_required", "Send the body as application/json.")
	}
	raw, err := io.ReadAll(rq.Body)
	if err != nil {
		return into, nil, err
	}
	sent, exact := readObject(raw, reflect.TypeFor[T]())
	if !exact || json.Unmarshal(raw, &into) != nil {
		return into, nil, invalidBody()
	}
	return into, sent, nil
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
	if p.Wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(p.Wait.Seconds())+1))
	}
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

func Show[T any](read func(rq *Request) (T, error)) Handler {
	return func(rq *Request) error {
		body, err := read(rq)
		return Answer(rq, http.StatusOK, body, err)
	}
}

func Change[B, T any](status int, change func(rq *Request, body B) (T, error)) Handler {
	return func(rq *Request) error {
		sent, err := Decode[B](rq)
		if err != nil {
			return err
		}
		body, err := change(rq, sent)
		return Answer(rq, status, body, err)
	}
}

func Do(change func(rq *Request) error) Handler {
	return func(rq *Request) error { return rq.Done(change(rq)) }
}

func DoWith[B any](change func(rq *Request, body B) error) Handler {
	return func(rq *Request) error {
		sent, err := Decode[B](rq)
		if err != nil {
			return err
		}
		return rq.Done(change(rq, sent))
	}
}
