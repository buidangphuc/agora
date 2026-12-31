package snapshot

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

const (
	humanPrefix = "human"
	defaultPage = 50
)

type Config struct {
	Pool     *pgxpool.Pool
	Langfuse langfuse.API
	HMACKey  string
	PageSize int
	Lookback time.Duration
}

type Stats struct {
	SkippedNoRequestID uint64
	PollErrors         uint64
}

type Poller struct {
	cfg     Config
	skipped atomic.Uint64
	errs    atomic.Uint64
}

func New(cfg Config) *Poller {
	if cfg.PageSize <= 0 {
		cfg.PageSize = defaultPage
	}
	return &Poller{cfg: cfg}
}

func (p *Poller) Stats() Stats {
	return Stats{SkippedNoRequestID: p.skipped.Load(), PollErrors: p.errs.Load()}
}

func (p *Poller) QuestionHash(q string) string {
	m := hmac.New(sha256.New, []byte(p.cfg.HMACKey))
	m.Write([]byte(strings.Join(strings.Fields(strings.ToLower(q)), " ")))
	return hex.EncodeToString(m.Sum(nil))
}

func (p *Poller) PollOnce(ctx context.Context) error {
	if err := p.poll(ctx); err != nil {
		p.errs.Add(1)
		return err
	}
	return nil
}

func (p *Poller) poll(ctx context.Context) error {
	var from time.Time
	if p.cfg.Lookback > 0 {
		from = time.Now().Add(-p.cfg.Lookback)
	}
	for page := 1; ; page++ {
		res, err := p.cfg.Langfuse.ListTraces(ctx, langfuse.TracesQuery{Tag: code.TagAssistant, From: from, Page: page, Limit: p.cfg.PageSize})
		if err != nil {
			return err
		}
		for _, tr := range res.Traces {
			if tr.RequestID == "" {
				p.skipped.Add(1)
				continue
			}
			kept, err := p.store(ctx, tr)
			if err != nil {
				return err
			}
			if !kept {
				continue
			}
			if err := p.refreshJudges(ctx, tr); err != nil {
				return err
			}
		}
		if page >= res.TotalPages {
			return nil
		}
	}
}

func tagValue(tags []string, prefix string) string {
	for _, t := range tags {
		if strings.HasPrefix(t, prefix) {
			return strings.TrimPrefix(t, prefix)
		}
	}
	return ""
}

func (p *Poller) store(ctx context.Context, tr langfuse.Trace) (bool, error) {
	tx, err := p.cfg.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ok, err := store.LockUserForIngest(ctx, tx, tr.UserID)
	if err != nil || !ok {
		return false, err
	}
	var arm *string
	if a := tagValue(tr.Tags, code.TagPrefixArm); a != "" {
		arm = &a
	}
	guard := tr.GuardVerdict
	if guard == "" {
		guard = code.GuardVerdictNone
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, arm, guard_verdict, latency_ms, token_cost, question_hash, trace_ts, gold_verdict, gold_criterion)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,NULLIF($12, ''),NULLIF($13, ''))
ON CONFLICT DO NOTHING`,
		tr.ID, tr.RequestID, tr.UserID, tr.Tags, tagValue(tr.Tags, code.TagPrefixFeature), arm, guard,
		tr.LatencyMS, tr.TokenCost, p.QuestionHash(tr.Question), tr.Timestamp, tr.GoldVerdict, tr.GoldCriterion); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

func (p *Poller) refreshJudges(ctx context.Context, tr langfuse.Trace) error {
	traceID := tr.ID
	for page := 1; ; page++ {
		res, err := p.cfg.Langfuse.ListScores(ctx, langfuse.ScoresQuery{TraceID: traceID, Page: page, Limit: p.cfg.PageSize})
		if err != nil {
			return err
		}
		batch := &pgx.Batch{}
		for _, s := range res.Scores {
			if strings.HasPrefix(s.Name, humanPrefix) {
				continue
			}
			batch.Queue(`
INSERT INTO eval_judge_scores (trace_id, judge, criterion, verdict, critique, scored_at)
SELECT $1,$2,$2,$3,$4,$5
WHERE EXISTS (SELECT 1 FROM eval_trace_snapshots WHERE trace_id = $1)
ON CONFLICT (trace_id, judge) DO UPDATE
SET verdict = EXCLUDED.verdict, critique = EXCLUDED.critique, scored_at = EXCLUDED.scored_at`,
				traceID, s.Name, s.Value, s.Comment, s.Timestamp)
		}
		if batch.Len() > 0 {
			if err := p.sendJudges(ctx, tr.UserID, batch); err != nil {
				return err
			}
		}
		if page >= res.TotalPages {
			return nil
		}
	}
}

func (p *Poller) sendJudges(ctx context.Context, userHMAC string, batch *pgx.Batch) error {
	tx, err := p.cfg.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	ok, err := store.LockUserForIngest(ctx, tx, userHMAC)
	if err != nil || !ok {
		return err
	}
	br := tx.SendBatch(ctx, batch)
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	if err := br.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
