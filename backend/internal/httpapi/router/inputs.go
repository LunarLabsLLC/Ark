package router

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
)

var Headers = []string{
	"Accept", "Accept-Encoding", "Authorization", "Content-Type", "Cookie", "If-Match", "If-Modified-Since", "If-None-Match", "If-Range",
	"If-Unmodified-Since", "Origin", "Range", "X-Csrf-Token",
}

func (r Route) QueryNames() []string {
	if r.List {
		return append([]string{"cursor", "limit"}, r.Query...)
	}
	return r.Query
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
