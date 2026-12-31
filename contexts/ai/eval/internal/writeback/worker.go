package writeback

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
)

const batchSize = 100

type Scorer interface {
	CreateScore(ctx context.Context, s langfuse.Score) error
}

type Config struct {
	Pool         *pgxpool.Pool
	Scores       Scorer
	PseudonymKey string
}

type Worker struct{ cfg Config }

func New(c Config) *Worker { return &Worker{cfg: c} }

type pending struct {
	id        int64
	labelID   int64
	itemID    string
	trace     string
	criterion string
	verdict   code.Verdict
	critique  string
	labeler   string
	synthetic bool
}

func (w *Worker) RunOnce(ctx context.Context) error {
	rows, err := w.cfg.Pool.Query(ctx, `
SELECT w.writeback_id, l.label_id, l.item_id::text, w.trace_id, l.criterion, l.verdict, l.critique, l.labeler_id, i.synthetic
FROM eval_writebacks w
JOIN eval_labels l ON l.label_id = w.label_id
JOIN eval_items i ON i.item_id = l.item_id
WHERE w.status = $2 AND l.source = $3
ORDER BY w.writeback_id
LIMIT $1`, batchSize, code.WorkPending, code.SourceBatch)
	if err != nil {
		return err
	}
	var todo []pending
	for rows.Next() {
		var p pending
		if err := rows.Scan(&p.id, &p.labelID, &p.itemID, &p.trace, &p.criterion, &p.verdict, &p.critique, &p.labeler, &p.synthetic); err != nil {
			rows.Close()
			return err
		}
		todo = append(todo, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range todo {
		s := langfuse.Score{
			ID:       p.itemID + "-" + strconv.FormatInt(p.labelID, 10),
			TraceID:  p.trace,
			Name:     "human_" + p.criterion,
			Value:    string(p.verdict),
			Metadata: map[string]string{"labeller": Pseudonym(w.cfg.PseudonymKey, p.labeler)},
		}
		if p.synthetic {
			s.Comment = p.critique
		}
		if err := w.cfg.Scores.CreateScore(ctx, s); err != nil {
			if _, uerr := w.cfg.Pool.Exec(ctx, `UPDATE eval_writebacks SET attempts = attempts + 1 WHERE writeback_id = $1`, p.id); uerr != nil {
				return uerr
			}
			continue
		}
		if _, err := w.cfg.Pool.Exec(ctx, `UPDATE eval_writebacks SET status = $2, attempts = attempts + 1 WHERE writeback_id = $1`, p.id, code.WorkDone); err != nil {
			return err
		}
	}
	return nil
}

func Pseudonym(key, labeler string) string {
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(labeler))
	return hex.EncodeToString(m.Sum(nil))[:16]
}
