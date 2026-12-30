package database

import (
	"context"
	"net"
	"slices"
	"sync"

	"github.com/jackc/pgx/v5"
)

type peers struct {
	mu      sync.Mutex
	reached []string
}

func (p *peers) addresses() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.reached)
}

func (p *peers) TraceConnectStart(ctx context.Context, _ pgx.TraceConnectStartData) context.Context {
	return ctx
}

func (p *peers) TraceConnectEnd(_ context.Context, end pgx.TraceConnectEndData) {
	if end.Err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if at, tcp := end.Conn.PgConn().Conn().RemoteAddr().(*net.TCPAddr); tcp && !slices.Contains(p.reached, at.String()) {
		p.reached = append(p.reached, at.String())
	}
}

func (p *peers) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	return ctx
}

func (p *peers) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
