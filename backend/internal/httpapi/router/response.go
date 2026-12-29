package router

import "net/http"

type response struct {
	http.ResponseWriter
	status int
	bytes  int64
}

var strictHeaders = map[string]string{
	"Cache-Control":                "private, no-store",
	"Content-Security-Policy":      "default-src 'none'; frame-ancestors 'none'",
	"Cross-Origin-Opener-Policy":   "same-origin",
	"Cross-Origin-Resource-Policy": "same-origin",
	"Referrer-Policy":              "no-referrer",
	"Strict-Transport-Security":    "max-age=31536000",
	"X-Content-Type-Options":       "nosniff",
}

func (r *response) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	for name, value := range strictHeaders {
		if r.Header().Get(name) == "" {
			r.Header().Set(name, value)
		}
	}
	r.ResponseWriter.WriteHeader(status)
}

func (r *response) Write(p []byte) (int, error) {
	r.WriteHeader(http.StatusOK)
	n, err := r.ResponseWriter.Write(p)
	r.bytes += int64(n)
	return n, err
}
