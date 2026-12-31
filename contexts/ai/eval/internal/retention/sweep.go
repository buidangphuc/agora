package retention

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

type Config struct {
	Pool          *pgxpool.Pool
	Scores        langfuse.API
	RetentionDays int
}

type Sweeper struct{ cfg Config }

func New(cfg Config) *Sweeper { return &Sweeper{cfg: cfg} }

func (s *Sweeper) SweepOnce(ctx context.Context) error {
	if err := s.expire(ctx); err != nil {
		return err
	}
	return store.DrainScorePurgeQueue(ctx, s.cfg.Pool, s.cfg.Scores)
}

func (s *Sweeper) expire(ctx context.Context) error {
	tx, err := s.cfg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `SELECT trace_id FROM eval_trace_snapshots
		WHERE trace_ts < now() - make_interval(days => $1) AND NOT ('`+code.TagSynthetic+`' = ANY(tags))
		UNION SELECT r.trace_id FROM eval_review_items r
		WHERE r.trace_ts < now() - make_interval(days => $1)
		  AND NOT EXISTS (SELECT 1 FROM eval_trace_snapshots s WHERE s.trace_id = r.trace_id)`, s.cfg.RetentionDays)
	if err != nil {
		return err
	}
	var traces []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			rows.Close()
			return err
		}
		traces = append(traces, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(traces) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `DELETE FROM eval_buyer_feedback WHERE request_id IN (SELECT request_id FROM eval_trace_snapshots WHERE trace_id = ANY($1) AND request_id <> '')`, traces); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM eval_behaviour WHERE request_id IN (SELECT request_id FROM eval_trace_snapshots WHERE trace_id = ANY($1) AND request_id <> '')`, traces); err != nil {
		return err
	}
	if err := store.EnqueueScorePurge(ctx, tx, traces); err != nil {
		return err
	}
	if err := store.DeleteTraceData(ctx, tx, traces); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
