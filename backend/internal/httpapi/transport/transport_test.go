package transport

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/problem"
	"github.com/LunarLabsLLC/Ark/backend/internal/platform/secret"
)

type inner struct {
	Kind string `json:"kind"`
}

type outer struct {
	inner
	One   *inner        `json:"one"`
	Many  []inner       `json:"many"`
	At    time.Time     `json:"at"`
	Key   secret.Secret `json:"key"`
	Extra *bool         `json:"extra,omitzero"`
}

func TestDecodeAcceptsOneSpellingOnly(t *testing.T) {
	const rest = `,"many":[{"kind":"b"}],"at":"2026-12-29T00:00:00Z","key":"secret"}`
	for body, code := range map[string]string{
		`{"kind":"a","one":{"kind":"c"}` + rest:              "",
		`{"kind":"a","one":null` + rest:                      "",
		` {"kind":"a","one":null,"extra":true` + rest + "\n": "",
		`{"kind":"a"` + rest:                                 "validation_failed",
		`{"kind":"a","one":null,"extra":null` + rest:         "validation_failed",
		`{"kind":"a","one":null,"Extra":true` + rest:         "invalid_body",
		`{"KIND":"a","one":null` + rest:                      "invalid_body",
		`{"kind":"a","\u212aind":"b","one":null` + rest:      "invalid_body",
		`{"kind":"a","one":{"Kind":"c"}` + rest:              "invalid_body",
		`{"kind":"a","one":{"kind":"c","kind":"d"}` + rest:   "invalid_body",
		`{"kind":"a","one":{"kind":"c","KIND":"d"}` + rest:   "invalid_body",
		`{"kind":"a","one":null,"many":[{"kind":"b"},{"kind":"b","KIND":"c"}],"at":"2026-12-29T00:00:00Z","key":"secret"}`: "invalid_body",
		`{"kind":"a","one":null,"other":1` + rest: "invalid_body",
		`{"kind":"a","one":null` + rest + `{}`:    "invalid_body",
		`{"kind":"a","one":null`:                  "invalid_body",
		`[]`:                                      "invalid_body",
		`null`:                                    "invalid_body",
		``:                                        "invalid_body",
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		read, err := Decode[outer](&Request{Request: r})
		refusal, _ := errors.AsType[*problem.Error](err)
		if code == "" && (err != nil || read.Kind != "a" || read.Many[0].Kind != "b" || read.Key.Reveal() != "secret") || code != "" && (refusal == nil || refusal.Code != code) {
			t.Errorf("%s = %+v %v, want %q", body, read, err, code)
		}
	}
}

func TestDecodeNamesAMissingFieldOfAnObject(t *testing.T) {
	type body struct {
		Key struct {
			ID      string     `json:"id"`
			Expires *time.Time `json:"expires"`
			Note    string     `json:"note,omitzero"`
		} `json:"key"`
	}
	for sent, field := range map[string]string{
		`{"key":{"id":"a","expires":null}}`: "", `{}`: "key", `{"key":null}`: "key", `{"key":{"id":"a"}}`: "key.expires",
		`{"key":{"id":null,"expires":null}}`: "key.id", `{"key":{"id":"a","expires":null,"note":null}}`: "key.note",
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", strings.NewReader(sent))
		r.Header.Set("Content-Type", "application/json")
		_, err := Decode[body](&Request{Request: r})
		refusal, _ := errors.AsType[*problem.Error](err)
		if field == "" && err != nil || field != "" && (refusal == nil || len(refusal.Fields) != 1 || refusal.Fields[0].Field != field) {
			t.Errorf("%s = %v, want %q", sent, err, field)
		}
	}
}
