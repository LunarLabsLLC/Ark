package fault

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"syscall"

	"github.com/jackc/pgx/v5/pgconn"
)

type fault struct {
	step  string
	cause error
}

func New(text string) error { return &fault{step: text} }

func Wrap(step string, cause error) error {
	if cause == nil {
		return nil
	}
	return &fault{step: step, cause: cause}
}

func (f *fault) Error() string {
	if f.cause == nil {
		return f.step
	}
	return f.step + ": " + Describe(f.cause)
}

func (f *fault) Unwrap() error { return f.cause }

var sqlState = regexp.MustCompile(`^[0-9A-Z]{5}$`)

func Describe(err error) string {
	if wrapped, ok := errors.AsType[*fault](err); ok {
		return wrapped.Error()
	}
	if answer, ok := errors.AsType[*pgconn.PgError](err); ok {
		if sqlState.MatchString(answer.Code) {
			return "the database answered with SQLSTATE " + answer.Code
		}
		return "the database answered with an unknown code"
	}
	if number, ok := errors.AsType[syscall.Errno](err); ok {
		return number.Error()
	}
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		return "the host name was not found"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, os.ErrDeadlineExceeded) {
		return "timed out"
	}
	if errors.Is(err, context.Canceled) {
		return "canceled"
	}
	for next := errors.Unwrap(err); next != nil; next = errors.Unwrap(err) {
		err = next
	}
	return fmt.Sprintf("unexpected %T", err)
}
