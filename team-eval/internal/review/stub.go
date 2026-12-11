package review

import (
	"context"
	"hash/fnv"
	"slices"
	"strconv"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/team-eval/internal/langfuse"
)

const (
	assistantTag = "assistant"
	guardFailTag = "guard_fail"
	syntheticTag = "synthetic"
	defaultPage  = 50
)

type Config struct {
	Pool       *pgxpool.Pool
	Langfuse   langfuse.API
	SampleRate float64
	Seed       int64
	PageSize   int
}

type Stats struct {
	PollErrors uint64
}

type Worker struct {
	cfg  Config
	errs atomic.Uint64
}

func New(c Config) *Worker {
	if c.PageSize <= 0 {
		c.PageSize = defaultPage
	}
	return &Worker{cfg: c}
}

func (w *Worker) Stats() Stats { return Stats{PollErrors: w.errs.Load()} }

func (w *Worker) PollOnce(ctx context.Context) error {
	if err := w.poll(ctx); err != nil {
		w.errs.Add(1)
		return err
	}
	return nil
}

func (w *Worker) sampled(traceID string) bool {
	h := fnv.New64a()
	_, _ = h.Write([]byte(strconv.FormatInt(w.cfg.Seed, 10) + "|" + traceID))
	u := float64(h.Sum64()>>11) / float64(uint64(1)<<53)
	return u < w.cfg.SampleRate
}

func (w *Worker) poll(ctx context.Context) error {
	var picked []langfuse.Trace
	for page := 1; ; page++ {
		res, err := w.cfg.Langfuse.ListTraces(ctx, langfuse.TracesQuery{Tag: assistantTag, Page: page, Limit: w.cfg.PageSize})
		if err != nil {
			return err
		}
		for _, tr := range res.Traces {
			if slices.Contains(tr.Tags, syntheticTag) {
				continue
			}
			if slices.Contains(tr.Tags, guardFailTag) || w.sampled(tr.ID) {
				picked = append(picked, tr)
			}
		}
		if page >= res.TotalPages {
			break
		}
	}
	for _, tr := range picked {
		cards := []byte(tr.Cards)
		if len(cards) == 0 {
			cards = []byte("[]")
		}
		if _, err := w.cfg.Pool.Exec(ctx, `
INSERT INTO eval_review_items (trace_id, question, answer, cards)
VALUES ($1, $2, $3, $4::jsonb)
ON CONFLICT (trace_id) DO NOTHING`, tr.ID, tr.Question, tr.Answer, string(cards)); err != nil {
			return err
		}
	}
	return nil
}
