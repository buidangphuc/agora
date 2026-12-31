package store

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/queue"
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

type IngestLocker interface {
	LockUserForIngest(ctx context.Context, tx pgx.Tx, userHMAC string) (bool, error)
}

type pgIngestLocker struct{}

func (pgIngestLocker) LockUserForIngest(ctx context.Context, tx pgx.Tx, userHMAC string) (bool, error) {
	return LockUserForIngest(ctx, tx, userHMAC)
}

type Option func(*Store)

func WithIngestLocker(l IngestLocker) Option {
	return func(s *Store) { s.locker = l }
}

type Store struct {
	pool   *pgxpool.Pool
	locker IngestLocker
}

func New(pool *pgxpool.Pool, opts ...Option) *Store {
	s := &Store{pool: pool, locker: pgIngestLocker{}}
	for _, o := range opts {
		o(s)
	}
	return s
}

var ErrBatchNotFound = errors.New("batch not found")

type SnapshotTrace struct {
	TraceID  string
	Tags     []string
	UserHMAC string
}

func (s *Store) SnapshotTraces(ctx context.Context) ([]SnapshotTrace, error) {
	rows, err := s.pool.Query(ctx, `SELECT trace_id, tags, user_hmac FROM eval_trace_snapshots WHERE '`+code.TagAssistant+`' = ANY(tags)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SnapshotTrace
	for rows.Next() {
		var t SnapshotTrace
		if err := rows.Scan(&t.TraceID, &t.Tags, &t.UserHMAC); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

type NewBatch struct {
	Size        int32
	Criterion   string
	Audience    code.Audience
	Features    []string
	GoldRatio   float64
	RepeatRatio float64
	DoubleRatio float64
	CreatedBy   string
}

type NewItem struct {
	TraceID   string
	Kind      code.ItemKind
	Expected  code.Verdict
	Synthetic bool
	Question  string
	Answer    string
	Cards     []byte
	Context   string
	UserHMAC  string
}

type BatchResult struct {
	ID          string
	ErasedUsers []string
}

func (s *Store) CreateBatch(ctx context.Context, b NewBatch, items []NewItem) (string, error) {
	res, err := s.InsertBatch(ctx, b, items)
	return res.ID, err
}

func (s *Store) InsertBatch(ctx context.Context, b NewBatch, items []NewItem) (BatchResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return BatchResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	erased, err := s.lockUsers(ctx, tx, items)
	if err != nil {
		return BatchResult{}, err
	}
	if len(erased) > 0 {
		kept := make([]NewItem, 0, len(items))
		for _, it := range items {
			if it.UserHMAC == "" || !slices.Contains(erased, it.UserHMAC) {
				kept = append(kept, it)
			}
		}
		items = kept
	}
	if b.Features == nil {
		b.Features = []string{}
	}
	var id string
	err = tx.QueryRow(ctx, `
INSERT INTO eval_batches (size, criterion, audience, features, gold_ratio, repeat_ratio, double_ratio, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING batch_id::text`,
		b.Size, b.Criterion, b.Audience, b.Features, b.GoldRatio, b.RepeatRatio, b.DoubleRatio, b.CreatedBy).Scan(&id)
	if err != nil {
		return BatchResult{}, err
	}
	batch := &pgx.Batch{}
	for _, it := range items {
		cards := it.Cards
		if len(cards) == 0 {
			cards = []byte("[]")
		}
		kind := it.Kind
		if kind == "" {
			kind = code.ItemOrdinary
		}
		var expected any
		if it.Expected != "" {
			expected = string(it.Expected)
		}
		batch.Queue(`INSERT INTO eval_items (batch_id, trace_id, kind, synthetic, question, answer, cards, context, expected_verdict)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, id, it.TraceID, string(kind), it.Synthetic, it.Question, it.Answer, cards, it.Context, expected)
	}
	br := tx.SendBatch(ctx, batch)
	for range items {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return BatchResult{}, fmt.Errorf("insert item: %w", err)
		}
	}
	if err := br.Close(); err != nil {
		return BatchResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return BatchResult{}, err
	}
	return BatchResult{ID: id, ErasedUsers: erased}, nil
}

func (s *Store) lockUsers(ctx context.Context, tx pgx.Tx, items []NewItem) ([]string, error) {
	var users []string
	for _, it := range items {
		if it.UserHMAC != "" {
			users = append(users, it.UserHMAC)
		}
	}
	slices.Sort(users)
	users = slices.Compact(users)
	var erased []string
	for _, u := range users {
		ok, err := s.locker.LockUserForIngest(ctx, tx, u)
		if err != nil {
			return nil, fmt.Errorf("lock user: %w", err)
		}
		if !ok {
			erased = append(erased, u)
		}
	}
	return erased, nil
}

func (s *Store) BatchItems(ctx context.Context, batchID string, v Viewer) ([]Item, error) {
	q := `SELECT item_id::text, trace_id, synthetic FROM eval_items WHERE batch_id = $1 AND kind = $2`
	if v != ViewerAdmin {
		q += ` AND synthetic`
	}
	rows, err := s.pool.Query(ctx, q+` ORDER BY trace_id`, batchID, code.ItemOrdinary)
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
SELECT (SELECT count(*) FROM eval_items WHERE batch_id = $1 AND kind = $2)::int,
       (SELECT count(*) FROM eval_tasks WHERE batch_id = $1 AND kind = $2 AND answered_at IS NOT NULL)::int,
       (SELECT count(*) FROM eval_tasks WHERE batch_id = $1 AND kind <> $2 AND answered_at IS NOT NULL)::int`, batchID, code.ItemOrdinary).
		Scan(&r.Size, &r.OrdinaryDone, &r.ControlsDone)
	if err != nil {
		return r, err
	}
	return r, s.shortfalls(ctx, batchID, &r)
}

func (s *Store) shortfalls(ctx context.Context, batchID string, r *BatchReport) error {
	var goldRatio float64
	var ordinary int
	if err := s.pool.QueryRow(ctx, `
SELECT b.gold_ratio, (SELECT count(*) FROM eval_items WHERE batch_id = b.batch_id AND kind = $2)::int
FROM eval_batches b WHERE b.batch_id = $1`, batchID, code.ItemOrdinary).Scan(&goldRatio, &ordinary); err != nil {
		return err
	}
	rows, err := s.pool.Query(ctx, `SELECT labeler_id, item_id::text, kind FROM eval_tasks WHERE batch_id = $1`, batchID)
	if err != nil {
		return err
	}
	defer rows.Close()
	byLabeler := map[string][]queue.Task{}
	for rows.Next() {
		var labeler, item, kind string
		if err := rows.Scan(&labeler, &item, &kind); err != nil {
			return err
		}
		byLabeler[labeler] = append(byLabeler[labeler], queue.Task{ItemID: item, Kind: queue.Kind(kind)})
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(byLabeler) == 0 {
		return nil
	}
	var queues [][]queue.Task
	var built []queue.Result
	for _, q := range byLabeler {
		placed := 0
		for _, t := range q {
			if t.Kind == queue.KindGold {
				placed++
			}
		}
		queues = append(queues, q)
		built = append(built, queue.Result{GoldPlaced: placed})
	}
	dr, err := s.pool.Query(ctx, `SELECT item_id::text FROM eval_items WHERE batch_id = $1 AND kind = $2`, batchID, code.ItemDouble)
	if err != nil {
		return err
	}
	defer dr.Close()
	var doubles []string
	for dr.Next() {
		var id string
		if err := dr.Scan(&id); err != nil {
			return err
		}
		doubles = append(doubles, id)
	}
	if err := dr.Err(); err != nil {
		return err
	}
	r.ShortfallDouble = int32(queue.ShortfallDouble(doubles, queues))                            //nolint:gosec
	r.ShortfallGold = int32(queue.ShortfallGold(queue.ControlCount(goldRatio, ordinary), built)) //nolint:gosec
	return nil
}
