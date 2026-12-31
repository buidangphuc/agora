package store

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
)

type AgreementLabel struct {
	Labeler string
	Source  code.LabelSource
	Verdict code.Verdict
}

type AgreementItem struct {
	Judge     string
	Verdict   code.Verdict
	TraceTime time.Time
	Labels    []AgreementLabel
}

func (s *Store) AgreementItems(ctx context.Context, from, to time.Time, judge string) ([]AgreementItem, error) {
	rows, err := s.pool.Query(ctx, `
SELECT j.score_id, j.judge, j.verdict, t.trace_ts, COALESCE(l.labeler_id, ''), COALESCE(l.source, ''), COALESCE(l.verdict, '')
FROM eval_judge_scores j
JOIN eval_trace_snapshots t ON t.trace_id = j.trace_id
LEFT JOIN eval_labels l ON l.trace_id = j.trace_id AND l.criterion = j.criterion
WHERE t.trace_ts >= $1 AND t.trace_ts < $2 AND ($3 = '' OR j.judge = $3)
ORDER BY j.score_id, l.label_id`, from, to, judge)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AgreementItem
	last := int64(-1)
	for rows.Next() {
		var id int64
		var it AgreementItem
		var l AgreementLabel
		if err := rows.Scan(&id, &it.Judge, &it.Verdict, &it.TraceTime, &l.Labeler, &l.Source, &l.Verdict); err != nil {
			return nil, err
		}
		if id != last {
			out = append(out, it)
			last = id
		}
		if l.Source != "" {
			cur := &out[len(out)-1]
			cur.Labels = append(cur.Labels, l)
		}
	}
	return out, rows.Err()
}
