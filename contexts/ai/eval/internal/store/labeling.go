package store

import (
	"context"
	"crypto/rand"
	"errors"
	mrand "math/rand/v2"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/queue"
)

var (
	ErrTaskNotFound = errors.New("task not found")
	ErrTaskAnswered = errors.New("task answered")
)

type TaskView struct {
	TaskID    string
	Question  string
	Answer    string
	Cards     []byte
	Context   string
	Remaining int32
}

func newRNG() *mrand.Rand {
	var seed [32]byte
	_, _ = rand.Read(seed[:])
	return mrand.New(mrand.NewChaCha8(seed)) //nolint:gosec
}

const oldestBatchSQL = `
SELECT b.batch_id::text FROM eval_batches b
WHERE EXISTS (SELECT 1 FROM eval_tasks t WHERE t.batch_id = b.batch_id AND t.labeler_id = $1 AND t.answered_at IS NULL)
   OR (NOT EXISTS (SELECT 1 FROM eval_tasks t WHERE t.batch_id = b.batch_id AND t.labeler_id = $1)
       AND EXISTS (SELECT 1 FROM eval_items i WHERE i.batch_id = b.batch_id AND i.kind = $3 AND (i.synthetic OR $2)))
ORDER BY b.created_at, b.batch_id LIMIT 1`

func (s *Store) NextTask(ctx context.Context, labeler string, v Viewer) (*TaskView, error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Release()
	var batch string
	err = conn.QueryRow(ctx, oldestBatchSQL, labeler, v == ViewerAdmin, code.ItemOrdinary).Scan(&batch)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := buildQueue(ctx, conn, batch, labeler, v); err != nil {
		return nil, err
	}
	tv := &TaskView{}
	err = conn.QueryRow(ctx, `
SELECT t.task_id::text, i.question, i.answer, i.cards, i.context,
       (SELECT count(*) FROM eval_tasks r WHERE r.batch_id = $1::uuid AND r.labeler_id = $2 AND r.answered_at IS NULL)::int
FROM eval_tasks t JOIN eval_items i ON i.item_id = t.item_id
WHERE t.batch_id = $1::uuid AND t.labeler_id = $2 AND t.answered_at IS NULL
ORDER BY t.position LIMIT 1`, batch, labeler).Scan(&tv.TaskID, &tv.Question, &tv.Answer, &tv.Cards, &tv.Context, &tv.Remaining)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return tv, nil
}

func buildQueue(ctx context.Context, conn *pgxpool.Conn, batch, labeler string, v Viewer) error {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1 || '/' || $2, 0))`, batch, labeler); err != nil {
		return err
	}
	var built bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM eval_tasks WHERE batch_id = $1::uuid AND labeler_id = $2)`, batch, labeler).Scan(&built); err != nil {
		return err
	}
	if built {
		return nil
	}
	rows, err := tx.Query(ctx, `
SELECT i.item_id::text, i.kind, b.gold_ratio, b.repeat_ratio
FROM eval_items i JOIN eval_batches b ON b.batch_id = i.batch_id
WHERE i.batch_id = $1::uuid AND (i.synthetic OR $2)
FOR KEY SHARE OF b`, batch, v == ViewerAdmin)
	if err != nil {
		return err
	}
	var p queue.Params
	for rows.Next() {
		var id string
		var kind code.ItemKind
		if err := rows.Scan(&id, &kind, &p.GoldRatio, &p.RepeatRatio); err != nil {
			rows.Close()
			return err
		}
		switch kind {
		case code.ItemOrdinary:
			p.Ordinary = append(p.Ordinary, id)
		case code.ItemGold:
			p.GoldPool = append(p.GoldPool, id)
		case code.ItemDouble:
			p.Doubles = append(p.Doubles, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	res := queue.Build(p, newRNG())
	rowsIn := make([][]any, len(res.Tasks))
	for i, t := range res.Tasks {
		rowsIn[i] = []any{uuid.NewString(), batch, t.ItemID, labeler, string(t.Kind), int32(i + 1)}
	}
	slices.SortFunc(rowsIn, func(a, b []any) int { return strings.Compare(a[0].(string), b[0].(string)) })
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"eval_tasks"}, []string{"task_id", "batch_id", "item_id", "labeler_id", "kind", "position"}, pgx.CopyFromRows(rowsIn)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type NewLabel struct {
	TaskID       string
	Labeler      string
	Verdict      code.Verdict
	Critique     string
	EditedAnswer string
}

func (s *Store) SubmitLabel(ctx context.Context, l NewLabel, v Viewer) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var itemID, trace, criterion string
	var answered bool
	err = tx.QueryRow(ctx, `
SELECT t.item_id::text, i.trace_id, b.criterion, t.answered_at IS NOT NULL
FROM eval_tasks t JOIN eval_items i ON i.item_id = t.item_id JOIN eval_batches b ON b.batch_id = t.batch_id
WHERE t.task_id = $1::uuid AND t.labeler_id = $2 AND (i.synthetic OR $3)
FOR UPDATE OF t`, l.TaskID, l.Labeler, v == ViewerAdmin).Scan(&itemID, &trace, &criterion, &answered)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrTaskNotFound
	}
	if err != nil {
		return err
	}
	if answered {
		return ErrTaskAnswered
	}
	var labelID int64
	if err := tx.QueryRow(ctx, `
INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, critique, edited_answer, mode, source)
VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING label_id`,
		l.TaskID, itemID, l.Labeler, trace, criterion, l.Verdict, l.Critique, l.EditedAnswer,
		code.ModeBlind, code.SourceBatch).Scan(&labelID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO eval_writebacks (label_id, trace_id) VALUES ($1, $2)`, labelID, trace); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE eval_tasks SET answered_at = NOW() WHERE task_id = $1::uuid`, l.TaskID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
