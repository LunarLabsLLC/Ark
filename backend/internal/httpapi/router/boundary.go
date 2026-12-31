package router

import (
	"bytes"
	"context"
	"log"
	"log/slog"
	"net"
	"net/http"
	"slices"
)

type connection struct {
	net.Conn
	answering bool
}

type connectionKey struct{}

func Serve(server *http.Server, listener net.Listener, logger *slog.Logger) error {
	handler := server.Handler
	server.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if conn, ok := r.Context().Value(connectionKey{}).(*connection); ok {
			conn.answering = true
		}
		handler.ServeHTTP(w, r)
	})
	server.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
		return context.WithValue(ctx, connectionKey{}, conn)
	}
	server.ConnState = func(conn net.Conn, state http.ConnState) {
		if conn, ok := conn.(*connection); ok && state == http.StateIdle {
			conn.answering = false
		}
	}
	server.ErrorLog = log.New(serverEvents{logger}, "", 0)
	return server.Serve(connections{listener})
}

func ServeTLS(server *http.Server, listener net.Listener, logger *slog.Logger) error {
	server.ErrorLog = log.New(serverEvents{logger}, "", 0)
	return server.ServeTLS(listener, "", "")
}

type connections struct{ net.Listener }

func (l connections) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &connection{Conn: conn}, nil
}

func (c *connection) CloseWrite() error {
	if half, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return half.CloseWrite()
	}
	return nil
}

var (
	statusLine  = []byte("HTTP/1.")
	lineEnd     = []byte("\r\n")
	wireHeaders = func() []byte {
		var lines bytes.Buffer
		for name, value := range strictHeaders {
			lines.WriteString(name + ": " + value + "\r\n")
		}
		return lines.Bytes()
	}()
)

func (c *connection) Write(p []byte) (int, error) {
	first, rest, found := bytes.Cut(p, lineEnd)
	if c.answering || !found || !bytes.HasPrefix(first, statusLine) {
		return c.Conn.Write(p)
	}
	if _, err := c.Conn.Write(slices.Concat(first, lineEnd, wireHeaders, rest)); err != nil {
		return 0, err
	}
	return len(p), nil
}

var knownEvents = []string{
	"http: Accept error", "http: TLS handshake error", "http: panic serving", "http: superfluous response.WriteHeader call",
}

type serverEvents struct{ log *slog.Logger }

func (e serverEvents) Write(line []byte) (int, error) {
	event := "http: other"
	for _, known := range knownEvents {
		if bytes.HasPrefix(line, []byte(known)) {
			event = known
		}
	}
	e.log.Warn("server event", "event", event)
	return len(line), nil
}
