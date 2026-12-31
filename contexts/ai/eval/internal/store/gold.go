package store

import (
	"context"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/queue"
)

type HandGold struct {
	TraceID  string
	Expected code.Verdict
}

func (s *Store) HandGold(ctx context.Context, criterion string) ([]HandGold, error) {
	rows, err := s.pool.Query(ctx, `
SELECT trace_id, lower(gold_verdict) FROM eval_trace_snapshots
WHERE '`+code.TagSynthetic+`' = ANY(tags) AND lower(gold_verdict) = ANY($2) AND gold_criterion = $1
ORDER BY trace_id`, criterion, []string{string(code.VerdictPass), string(code.VerdictFail)})
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HandGold
	for rows.Next() {
		var g HandGold
		if err := rows.Scan(&g.TraceID, &g.Expected); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) ConsensusGold(ctx context.Context, criterion string, weight func(labeler string) float64) ([]NewItem, error) {
	rows, err := s.pool.Query(ctx, `
SELECT l.item_id::text, l.labeler_id, l.mode, l.criterion, l.verdict
FROM eval_labels l JOIN eval_items i ON i.item_id = l.item_id
WHERE l.source = $2 AND l.mode = $3 AND l.criterion = $1 AND i.synthetic AND i.kind = $4`,
		criterion, code.SourceBatch, code.ModeBlind, code.ItemOrdinary)
	if err != nil {
		return nil, err
	}
	var labels []queue.Label
	seen := map[string]bool{}
	var items []queue.PoolItem
	for rows.Next() {
		var l queue.Label
		if err := rows.Scan(&l.ItemID, &l.Labeler, &l.Mode, &l.Criterion, &l.Verdict); err != nil {
			rows.Close()
			return nil, err
		}
		l.Weight = weight(l.Labeler)
		labels = append(labels, l)
		if !seen[l.ItemID] {
			seen[l.ItemID] = true
			items = append(items, queue.PoolItem{ItemID: l.ItemID, Synthetic: true})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	pool := queue.GoldPool(criterion, items, labels)
	if len(pool) == 0 {
		return nil, nil
	}
	expected := make(map[string]code.Verdict, len(pool))
	ids := make([]string, 0, len(pool))
	for _, g := range pool {
		expected[g.ItemID] = g.Expected
		ids = append(ids, g.ItemID)
	}
	trows, err := s.pool.Query(ctx, `
SELECT item_id::text, trace_id, question, answer, cards, context FROM eval_items
WHERE item_id = ANY($1::uuid[]) ORDER BY trace_id, item_id`, ids)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	var out []NewItem
	traces := map[string]bool{}
	for trows.Next() {
		var id string
		it := NewItem{Kind: code.ItemGold, Synthetic: true}
		if err := trows.Scan(&id, &it.TraceID, &it.Question, &it.Answer, &it.Cards, &it.Context); err != nil {
			return nil, err
		}
		if traces[it.TraceID] {
			continue
		}
		traces[it.TraceID] = true
		it.Expected = expected[id]
		out = append(out, it)
	}
	return out, trows.Err()
}
