package router

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/LunarLabsLLC/Ark/backend/internal/platform/validate"
)

var Headers = []string{
	"Accept", "Accept-Encoding", "Authorization", "Content-Type", "Cookie", "If-Match", "If-Modified-Since", "If-None-Match", "If-Range",
	"If-Unmodified-Since", "Origin", "Range", "User-Agent", "X-Csrf-Token",
}

func (r Route) QueryNames() []string {
	if r.List {
		return append([]string{"cursor", "limit"}, r.Query...)
	}
	return r.Query
}

func browserOf(r *http.Request) string {
	const longest = 255
	seen := strings.Map(func(c rune) rune {
		if unicode.In(c, unicode.Cf, unicode.Zl, unicode.Zp) {
			return -1
		}
		return c
	}, validate.Printed(r.UserAgent()))
	named := []rune(strings.TrimSpace(seen))
	return strings.TrimSpace(string(named[:min(len(named), longest)]))
}

func declaredInput(route Route, r *http.Request) *http.Request {
	r = r.WithContext(r.Context())
	r.Header, r.Trailer, r.Host, r.Close = maps.Clone(r.Header), nil, "", false
	maps.DeleteFunc(r.Header, func(name string, _ []string) bool { return !slices.Contains(Headers, name) })
	query := r.URL.Query()
	maps.DeleteFunc(query, func(name string, _ []string) bool { return !slices.Contains(route.QueryNames(), name) })
	r.URL = &url.URL{Path: r.URL.Path, RawPath: r.URL.RawPath, RawQuery: query.Encode()}
	r.RequestURI = r.URL.RequestURI()
	return r
}
