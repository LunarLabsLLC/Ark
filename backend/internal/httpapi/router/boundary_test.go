package router

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func boundary(t *testing.T, log io.Writer, handler http.HandlerFunc) string {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server, ended := &http.Server{Handler: handler, ReadHeaderTimeout: time.Second}, make(chan error, 1)
	go func() { ended <- Serve(server, listener, slog.New(slog.NewJSONHandler(log, nil))) }()
	t.Cleanup(func() {
		_ = server.Close()
		if err := <-ended; !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})
	return "http://" + listener.Addr().String()
}

func fetch(t *testing.T, method, url string, body io.Reader) (header http.Header, content string, err error) {
	t.Helper()
	r, err := http.NewRequestWithContext(t.Context(), method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Expect", "100-continue")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	return res.Header, string(raw), err
}

func TestTheBoundaryLeavesAnswersOfHandlersAlone(t *testing.T) {
	want := strings.Repeat("HTTP/1.1 200 OK\r\n", 20_000)
	url := boundary(t, io.Discard, func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
		}
		for part := want; part != ""; part = part[len("HTTP/1.1 200 OK\r\n"):] {
			_, _ = io.WriteString(w, part[:len("HTTP/1.1 200 OK\r\n")])
			if len(part)%17_000 == 0 {
				_ = http.NewResponseController(w).Flush()
			}
		}
	})
	for range 3 {
		header, got, err := fetch(t, http.MethodPost, url, strings.NewReader("body"))
		if err != nil {
			t.Fatal(err)
		}
		if got != want || header.Get("Referrer-Policy") != "" {
			t.Errorf("the boundary changed an answer: %d bytes, want %d", len(got), len(want))
		}
	}
}

func TestServerEventsHoldNoText(t *testing.T) {
	const marked = "marked-secret"
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	for line, want := range map[string]string{
		"http: panic serving 192.0.2.1:9: " + marked + "\ngoroutine 1": `"event":"http: panic serving"`,
		"http: invalid Content-Length of " + marked:                    `"event":"http: other"`,
		marked: `"event":"http: other"`,
	} {
		logs.Reset()
		if n, err := (serverEvents{log}).Write([]byte(line)); n != len(line) || err != nil {
			t.Errorf("wrote %d bytes, %v", n, err)
		}
		if strings.Contains(logs.String(), marked) || !strings.Contains(logs.String(), want) {
			t.Errorf("the log lacks %s or contains the marked text", want)
		}
	}
}

type logLines chan string

func (l logLines) Write(line []byte) (int, error) {
	l <- string(line)
	return len(line), nil
}

func TestAPanicOutsideTheRouterIsLoggedWithoutItsText(t *testing.T) {
	const marked = "marked-secret"
	lines := make(logLines, 10)
	url := boundary(t, lines, func(http.ResponseWriter, *http.Request) { panic(marked) })
	if _, _, err := fetch(t, http.MethodGet, url, nil); err == nil {
		t.Error("the request was answered")
	}
	if line := <-lines; strings.Contains(line, marked) || !strings.Contains(line, "http: panic serving") {
		t.Error("the log lacks the event or contains the marked text")
	}
}
