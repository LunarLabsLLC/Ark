package egress

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
)

func ServeProxy(ctx context.Context, listener net.Listener, authority string, network Network, rules Rules) error {
	route := &client{network: network, rules: rules}
	server := &http.Server{
		ReadHeaderTimeout: connectTimeout,
		MaxHeaderBytes:    maxHeaderBytes,
		ErrorLog:          log.New(io.Discard, "", 0),
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodConnect || r.RequestURI != authority || r.Host != authority || r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			dial, cancel := context.WithTimeout(ctx, connectTimeout)
			target, err := route.dial(dial, "tcp", authority)
			cancel()
			if err != nil {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			defer target.Close()
			source, buf, err := http.NewResponseController(w).Hijack()
			if err != nil {
				return
			}
			defer source.Close()
			stop := context.AfterFunc(ctx, func() {
				_ = source.Close()
				_ = target.Close()
			})
			defer stop()
			if _, err := io.WriteString(source, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
				return
			}
			go func() {
				_, _ = io.Copy(target, buf.Reader)
				_ = target.Close()
			}()
			_, _ = io.Copy(source, target)
		}),
	}
	defer server.Close()
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	return server.Serve(listener)
}
