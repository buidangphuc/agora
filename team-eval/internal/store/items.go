package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Viewer int

const (
	ViewerLabeler Viewer = iota + 1
	ViewerAdmin
)

type Item struct {
	ItemID    string
	TraceID   string
	Synthetic bool
}

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

var ErrBatchNotFound = errors.New("batch not found")

type SnapshotTrace struct {
	TraceID string
	Tags    []string
}

func (s *Store) SnapshotTraces(ctx context.Context) ([]SnapshotTrace, error) {
	rows, err := s.pool.Query(ctx, `SELECT trace_id, tags FROM eval_trace_snapshots WHERE 'assistant' = ANY(tags)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SnapshotTrace
	for rows.Next() {
		var t SnapshotTrace
		if err := rows.Scan(&t.TraceID, &t.Tags); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type NewBatch struct {
	Size        int32
	Criterion   string
	Audience    string
	Features    []string
	GoldRatio   float64
	RepeatRatio float64
	DoubleRatio float64
	CreatedBy   string
}

type NewItem struct {
	TraceID   string
	Kind      string
	Expected  string
	Synthetic bool
	Question  string
	Answer    string
	Cards     []byte
	Context   string
}

func (s *Store) CreateBatch(ctx context.Context, b NewBatch, items []NewItem) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if b.Features == nil {
		b.Features = []string{}
	}
	var id string
	err = tx.QueryRow(ctx, `
INSERT INTO eval_batches (size, criterion, audience, features, gold_ratio, repeat_ratio, double_ratio, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING batch_id::text`,
		b.Size, b.Criterion, b.Audience, b.Features, b.GoldRatio, b.RepeatRatio, b.DoubleRatio, b.CreatedBy).Scan(&id)
	if err != nil {
		return "", err
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		cards := it.Cards
		if len(cards) == 0 {
			cards = []byte("[]")
		}
		kind := it.Kind
		if kind == "" {
			kind = "ordinary"
		}
		var expected any
		if it.Expected != "" {
			expected = it.Expected
		}
		batch.Queue(`INSERT INTO eval_items (batch_id, trace_id, kind, synthetic, question, answer, cards, context, expected_verdict)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, id, it.TraceID, kind, it.Synthetic, it.Question, it.Answer, cards, it.Context, expected)
	}
	br := tx.SendBatch(ctx, batch)
	for range items {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return "", fmt.Errorf("insert item: %w", err)
		}
	}
	if err := br.Close(); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return id, nil
}

func (s *Store) BatchItems(ctx context.Context, batchID string, v Viewer) ([]Item, error) {
	q := `SELECT item_id::text, trace_id, synthetic FROM eval_items WHERE batch_id = $1 AND kind = 'ordinary'`
	if v != ViewerAdmin {
		q += ` AND synthetic`
	}
	rows, err := s.pool.Query(ctx, q+` ORDER BY trace_id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ItemID, &it.TraceID, &it.Synthetic); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

type BatchReport struct {
	Size            int32
	OrdinaryDone    int32
	ControlsDone    int32
	ShortfallGold   int32
	ShortfallDouble int32
}

func (s *Store) BatchReport(ctx context.Context, batchID string) (BatchReport, error) {
	var r BatchReport
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM eval_batches WHERE batch_id = $1)`, batchID).Scan(&exists); err != nil {
		return r, err
	}
	if !exists {
		return r, ErrBatchNotFound
	}
	err := s.pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM eval_items WHERE batch_id = $1 AND kind = 'ordinary')::int,
       (SELECT count(*) FROM eval_tasks WHERE batch_id = $1 AND kind = 'ordinary' AND answered_at IS NOT NULL)::int,
       (SELECT count(*) FROM eval_tasks WHERE batch_id = $1 AND kind <> 'ordinary' AND answered_at IS NOT NULL)::int`, batchID).
		Scan(&r.Size, &r.OrdinaryDone, &r.ControlsDone)
	return r, err
}
