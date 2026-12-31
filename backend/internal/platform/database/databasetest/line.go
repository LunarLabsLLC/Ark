package databasetest

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type Line struct {
	URL *url.URL

	t     testing.TB
	to    string
	mu    sync.Mutex
	part  string
	next  chan *Commit
	down  bool
	conns []net.Conn
}

type wire struct {
	t              testing.TB
	client, server net.Conn
	mu             sync.Mutex
	kept           chan []byte
}

type Commit struct {
	*wire
	message, answer []byte
	ended           chan struct{}
}

func NewLine(t testing.TB, to *url.URL) *Line {
	t.Helper()
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := &Line{URL: new(*to), t: t, to: to.Host}
	l.URL.Host = listener.Addr().String()
	t.Cleanup(func() {
		listener.Close()
		l.Down(true)
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			go l.carry(client)
		}
	}()
	return l
}

func (l *Line) Hold(part string) <-chan *Commit {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.part, l.next = part, make(chan *Commit, 1)
	return l.next
}

func (l *Line) Down(down bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.down = down
	if down {
		for _, conn := range l.conns {
			conn.Close()
		}
		l.conns = nil
	}
}

func (l *Line) joins(conn net.Conn) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.down {
		conn.Close()
		return false
	}
	l.conns = append(l.conns, conn)
	return true
}

func (l *Line) heldAfter(statements string) chan<- *Commit {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.next == nil || !strings.Contains(statements, l.part) {
		return nil
	}
	next := l.next
	l.next = nil
	return next
}

func (l *Line) carry(client net.Conn) {
	defer client.Close()
	if !l.joins(client) {
		return
	}
	server, err := new(net.Dialer).DialContext(context.WithoutCancel(l.t.Context()), "tcp", l.to)
	if err != nil {
		return
	}
	defer server.Close()
	if !l.joins(server) {
		return
	}
	w := &wire{t: l.t, client: client, server: server}
	go func() {
		defer client.Close()
		_, _ = io.Copy(w, server)
	}()
	message, err := frame(client, 0)
	prepared, statements := map[string]string{}, ""
	for ; err == nil; message, err = frame(client, 1) {
		if fields := bytes.Split(message[5:], []byte{0}); len(fields) > 1 {
			switch message[0] {
			case 'P':
				prepared[string(fields[0])] = string(fields[1])
			case 'B':
				statements += prepared[string(fields[1])]
			case 'Q':
				switch text := string(fields[0]); {
				case strings.HasPrefix(text, "begin"):
					statements = ""
				case text == "commit":
					if next := l.heldAfter(statements); next != nil {
						if !w.hold(next, message) {
							return
						}
						continue
					}
				}
			}
		}
		if _, err := server.Write(message); err != nil {
			return
		}
	}
}

func frame(from io.Reader, kind int) ([]byte, error) {
	head := make([]byte, kind+4)
	if _, err := io.ReadFull(from, head); err != nil {
		return nil, err
	}
	whole := append(head, make([]byte, max(4, binary.BigEndian.Uint32(head[kind:]))-4)...)
	_, err := io.ReadFull(from, whole[len(head):])
	return whole, err
}

func (w *wire) Write(answer []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.kept != nil {
		w.kept <- bytes.Clone(answer)
		return len(answer), nil
	}
	return w.client.Write(answer)
}

func (w *wire) hold(next chan<- *Commit, message []byte) (answered bool) {
	w.mu.Lock()
	w.kept = make(chan []byte, 10)
	w.mu.Unlock()
	c := &Commit{wire: w, message: message, ended: make(chan struct{})}
	next <- c
	select {
	case <-c.ended:
	case <-w.t.Context().Done():
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.kept == nil
}

func (c *Commit) Arrives() {
	c.t.Helper()
	if _, err := c.server.Write(c.message); err != nil {
		c.t.Fatal(err)
	}
	select {
	case c.answer = <-c.kept:
	case <-time.After(20 * time.Second):
		c.t.Fatal("the database does not answer a commit")
	}
}

func (c *Commit) Answers() {
	c.t.Helper()
	c.mu.Lock()
	c.kept = nil
	_, err := c.client.Write(c.answer)
	c.mu.Unlock()
	if err != nil {
		c.t.Fatal(err)
	}
	c.Ends()
}

func (c *Commit) Breaks() { c.client.Close() }

func (c *Commit) Ends() { close(c.ended) }
