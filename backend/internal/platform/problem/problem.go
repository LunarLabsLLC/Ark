package problem

import (
	"fmt"
	"net/http"
	"time"
)

type Field struct {
	Field  string `json:"field"`
	Detail string `json:"detail"`
}

type Error struct {
	Status int
	Code   string
	Detail string
	Fields []Field
	Wait   time.Duration
	Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Detail)
}

func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && other.Code == e.Code
}

func New(status int, code, detail string) *Error {
	return &Error{Status: status, Code: code, Detail: detail}
}

func Invalid(fields ...Field) *Error {
	return &Error{
		Status: http.StatusUnprocessableEntity,
		Code:   "validation_failed",
		Detail: "Some fields are not valid.",
		Fields: fields,
	}
}

func InvalidField(field, detail string) *Error {
	return Invalid(Field{Field: field, Detail: detail})
}

func FailedProof(field, detail string) *Error {
	refusal := InvalidField(field, detail)
	refusal.Reason = "proof_failed"
	return refusal
}

func TooMany(wait time.Duration) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Detail: "Too many requests. Wait and try again.", Wait: wait}
}

func NoSuchRoute() *Error {
	return New(http.StatusNotFound, "no_such_route", "This path does not exist.")
}

func NotFound(thing string) *Error {
	return New(http.StatusNotFound, "not_found", "This "+thing+" does not exist or you cannot access it.")
}

func Conflict(code, detail string) *Error {
	return New(http.StatusConflict, code, detail)
}

func Forbidden(code, detail string) *Error {
	return New(http.StatusForbidden, code, detail)
}
