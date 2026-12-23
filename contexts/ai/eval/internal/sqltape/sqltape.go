package sqltape

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const entryWidth = 60

type Tape struct {
	mu     sync.Mutex
	calls  []string
	batch  [][]any
	sql    int
	failAt int
}

func Pool(t *testing.T, base *pgxpool.Pool) (*pgxpool.Pool, *Tape) {
	t.Helper()
	tape := &Tape{}
	cfg := base.Config()
	cfg.ConnConfig.Tracer = tape
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool, tape
}

func (p *Tape) Reset(failAt int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls, p.batch, p.sql, p.failAt = nil, nil, 0, failAt
}

func (p *Tape) Note(call string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, call)
}

func (p *Tape) Calls() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.calls)
}

func (p *Tape) BatchArgs() [][]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.batch)
}

func (p *Tape) statement(ctx context.Context, call string) context.Context {
	p.Note(call)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sql++
	if p.sql != p.failAt {
		return ctx
	}
	broken, cancel := context.WithCancel(ctx)
	cancel()
	return broken
}

func (p *Tape) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	s := strings.Join(strings.Fields(d.SQL), " ")
	return p.statement(ctx, strings.TrimSpace(s[:min(len(s), entryWidth)]))
}

func (p *Tape) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (p *Tape) TraceBatchStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceBatchStartData) context.Context {
	p.mu.Lock()
	for _, q := range d.Batch.QueuedQueries {
		p.batch = append(p.batch, q.Arguments)
	}
	p.mu.Unlock()
	return p.statement(ctx, fmt.Sprintf("batch of %d", d.Batch.Len()))
}

func (p *Tape) TraceBatchQuery(context.Context, *pgx.Conn, pgx.TraceBatchQueryData) {}

func (p *Tape) TraceBatchEnd(context.Context, *pgx.Conn, pgx.TraceBatchEndData) {}
