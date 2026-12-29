package problem

import (
	"fmt"
	"net/http"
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
}

func (e *Error) Error() string {
	return fmt.Sprintf("%s: %s", e.Code, e.Detail)
}

func New(status int, code, detail string) *Error {
	return &Error{Status: status, Code: code, Detail: detail}
}

func InvalidField(field, detail string) *Error {
	return &Error{
		Status: http.StatusUnprocessableEntity,
		Code:   "validation_failed",
		Detail: "Some fields are not valid.",
		Fields: []Field{{Field: field, Detail: detail}},
	}
}

func NoSuchRoute() *Error {
	return New(http.StatusNotFound, "no_such_route", "This path does not exist.")
}
