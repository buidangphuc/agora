package store

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
)

const humanScorePrefix = "human_"

func EnqueueScorePurge(ctx context.Context, tx pgx.Tx, traces []string) error {
	if len(traces) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO eval_score_purge_queue (trace_id) SELECT unnest($1::text[]) ON CONFLICT DO NOTHING`, traces)
	return err
}

func DeleteTraceData(ctx context.Context, tx pgx.Tx, traces []string) error {
	if len(traces) == 0 {
		return nil
	}
	stmts := []string{
		`DELETE FROM eval_tasks WHERE item_id IN (SELECT item_id FROM eval_items WHERE trace_id = ANY($1))`,
		`DELETE FROM eval_tasks WHERE task_id IN (SELECT task_id FROM eval_labels WHERE trace_id = ANY($1) AND task_id IS NOT NULL)`,
		`DELETE FROM eval_labels WHERE trace_id = ANY($1)`,
		`DELETE FROM eval_items WHERE trace_id = ANY($1)`,
		`DELETE FROM eval_review_items WHERE trace_id = ANY($1)`,
		`DELETE FROM eval_judge_scores WHERE trace_id = ANY($1)`,
		`DELETE FROM eval_trace_snapshots WHERE trace_id = ANY($1)`,
	}
	for _, q := range stmts {
		if _, err := tx.Exec(ctx, q, traces); err != nil {
			return err
		}
	}
	return nil
}

func DrainScorePurgeQueue(ctx context.Context, pool *pgxpool.Pool, api langfuse.API) error {
	rows, err := pool.Query(ctx, `SELECT trace_id FROM eval_score_purge_queue ORDER BY created_at, trace_id`)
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
	for _, t := range traces {
		if purgeTraceScores(ctx, api, t) == nil {
			if _, err := pool.Exec(ctx, `DELETE FROM eval_score_purge_queue WHERE trace_id = $1`, t); err != nil {
				return err
			}
			continue
		}
		if _, err := pool.Exec(ctx, `UPDATE eval_score_purge_queue SET attempts = attempts + 1 WHERE trace_id = $1`, t); err != nil {
			return err
		}
	}
	return nil
}

func purgeTraceScores(ctx context.Context, api langfuse.API, trace string) error {
	var ids []string
	for page := 1; ; page++ {
		p, err := api.ListScores(ctx, langfuse.ScoresQuery{TraceID: trace, Page: page, Limit: 100})
		if err != nil {
			return err
		}
		for _, s := range p.Scores {
			if strings.HasPrefix(s.Name, humanScorePrefix) {
				ids = append(ids, s.ID)
			}
		}
		if page >= p.TotalPages {
			break
		}
	}
	for _, id := range ids {
		if err := api.DeleteScore(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
