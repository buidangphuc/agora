package analytics

import (
	"context"
	"log/slog"
	"sync/atomic"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	Action       string
	PrincipalID  string
	ImpressionID string
}

type Source interface {
	Events(ctx context.Context) ([]Event, error)
}

type Checker interface {
	GetUserConsent(ctx context.Context, userID string) (bool, error)
}

type Config struct {
	Pool    *pgxpool.Pool
	Consent Checker
	Source  Source
	Dir     string
}

type Stats struct {
	Errors           uint64
	DroppedNoConsent uint64
}

type Puller struct {
	pool    *pgxpool.Pool
	consent Checker
	source  Source
	errors  atomic.Uint64
	dropped atomic.Uint64
}

func New(c Config) *Puller {
	src := c.Source
	if src == nil {
		src = ParquetDir(c.Dir)
	}
	return &Puller{pool: c.Pool, consent: c.Consent, source: src}
}

func (p *Puller) Stats() Stats {
	return Stats{Errors: p.errors.Load(), DroppedNoConsent: p.dropped.Load()}
}

const repeatWindow = "30 minutes"

type impression struct {
	principal string
	seen      bool
	click     bool
	cart      bool
}

type snapshot struct {
	traceID string
	arm     string
	day     string
	repeat  bool
}

type armDay struct {
	arm, day string
}

type armCounts struct {
	impressions, clicks, carts int64
}

func (p *Puller) PullOnce(ctx context.Context) error {
	if err := p.pull(ctx); err != nil {
		p.errors.Add(1)
		slog.ErrorContext(ctx, "analytics pull failed", "error", err)
	}
	return nil
}

func (p *Puller) pull(ctx context.Context) error {
	events, err := p.source.Events(ctx)
	if err != nil {
		return err
	}
	groups := map[string]*impression{}
	for _, e := range events {
		if e.ImpressionID == "" {
			continue
		}
		g := groups[e.ImpressionID]
		if g == nil {
			g = &impression{principal: e.PrincipalID}
			groups[e.ImpressionID] = g
		}
		switch e.Action {
		case "impression":
			g.seen = true
		case "card_click":
			g.click = true
		case "add_to_cart":
			g.cart = true
		}
	}
	snaps, err := p.snapshots(ctx, groups)
	if err != nil {
		return err
	}
	consent := map[string]bool{}
	counts := map[armDay]*armCounts{}
	labels := map[string]string{}
	labeler := map[string]string{}
	for req, g := range groups {
		s, ok := snaps[req]
		if !ok {
			continue
		}
		granted, known := consent[g.principal]
		if !known {
			granted, err = p.consent.GetUserConsent(ctx, g.principal)
			if err != nil {
				return err
			}
			consent[g.principal] = granted
		}
		if !granted {
			p.dropped.Add(1)
			continue
		}
		if s.arm != "" && g.seen {
			k := armDay{s.arm, s.day}
			c := counts[k]
			if c == nil {
				c = &armCounts{}
				counts[k] = c
			}
			c.impressions++
			if g.click {
				c.clicks++
			}
			if g.cart {
				c.carts++
			}
		}
		switch {
		case g.click || g.cart:
			labels[s.traceID] = "pass"
		case s.repeat:
			labels[s.traceID] = "fail"
		default:
			continue
		}
		labeler[s.traceID] = g.principal
	}
	return p.store(ctx, labels, labeler, counts)
}

func (p *Puller) snapshots(ctx context.Context, groups map[string]*impression) (map[string]snapshot, error) {
	ids := make([]string, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	rows, err := p.pool.Query(ctx, `
SELECT s.request_id, s.trace_id, COALESCE(s.arm, ''), (s.trace_ts AT TIME ZONE 'UTC')::date::text,
       s.user_hmac <> '' AND s.question_hash <> '' AND EXISTS (
         SELECT 1 FROM eval_trace_snapshots r
         WHERE r.user_hmac = s.user_hmac AND r.question_hash = s.question_hash AND r.trace_id <> s.trace_id
           AND r.trace_ts > s.trace_ts AND r.trace_ts <= s.trace_ts + interval '`+repeatWindow+`')
FROM eval_trace_snapshots s
WHERE s.request_id = ANY($1) AND NOT ('synthetic' = ANY(s.tags))`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]snapshot{}
	for rows.Next() {
		var req string
		var s snapshot
		if err := rows.Scan(&req, &s.traceID, &s.arm, &s.day, &s.repeat); err != nil {
			return nil, err
		}
		out[req] = s
	}
	return out, rows.Err()
}

func (p *Puller) store(ctx context.Context, labels, labeler map[string]string, counts map[armDay]*armCounts) error {
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for trace, verdict := range labels {
		if _, err := tx.Exec(ctx, `
INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source)
VALUES ($1, $2, 'helpful', $3, 'covert', 'behaviour')
ON CONFLICT (trace_id) WHERE source = 'behaviour'
DO UPDATE SET verdict = EXCLUDED.verdict, labeler_id = EXCLUDED.labeler_id`, labeler[trace], trace, verdict); err != nil {
			return err
		}
	}
	if err := upsertDaily(ctx, tx); err != nil {
		return err
	}
	for k, c := range counts {
		if _, err := tx.Exec(ctx, `
UPDATE eval_ab_daily SET consented_impressions = $3, card_clicks = $4, add_to_carts = $5
WHERE arm = $1 AND day = $2::date`, k.arm, k.day, c.impressions, c.clicks, c.carts); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func upsertDaily(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
INSERT INTO eval_ab_daily (arm, day, replies, errors, p95_latency_ms, token_cost, consented_impressions, card_clicks, add_to_carts)
SELECT arm, (trace_ts AT TIME ZONE 'UTC')::date, COUNT(*),
       COUNT(*) FILTER (WHERE 'guard_error' = ANY(tags)),
       COALESCE(percentile_disc(0.95) WITHIN GROUP (ORDER BY latency_ms), 0),
       COALESCE(AVG(token_cost), 0), 0, 0, 0
FROM eval_trace_snapshots
WHERE arm IS NOT NULL AND NOT ('synthetic' = ANY(tags))
GROUP BY 1, 2
ON CONFLICT (arm, day) DO UPDATE SET
  replies = EXCLUDED.replies, errors = EXCLUDED.errors,
  p95_latency_ms = EXCLUDED.p95_latency_ms, token_cost = EXCLUDED.token_cost,
  consented_impressions = 0, card_clicks = 0, add_to_carts = 0`)
	return err
}
