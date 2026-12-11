package store

import (
	"context"
	"sort"

	"github.com/buidangphuc/team-eval/internal/reliability"
)

type LabelerReliability struct {
	LabelerID string
	Metrics   reliability.Metrics
}

type answer struct {
	labeler, kind, item, verdict, expected string
	hasExpected                            bool
}

func (s *Store) LabelerReliability(ctx context.Context) ([]LabelerReliability, error) {
	rows, err := s.pool.Query(ctx, `
SELECT t.labeler_id, t.kind, t.item_id::text, l.verdict, i.expected_verdict
FROM eval_tasks t
JOIN eval_labels l ON l.task_id = t.task_id
JOIN eval_items i ON i.item_id = t.item_id
WHERE t.kind IN ('gold', 'repeat', 'double')
   OR (t.kind = 'ordinary' AND EXISTS (
        SELECT 1 FROM eval_tasks r WHERE r.item_id = t.item_id AND r.labeler_id = t.labeler_id AND r.kind = 'repeat'))`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []answer
	for rows.Next() {
		var a answer
		var exp *string
		if err := rows.Scan(&a.labeler, &a.kind, &a.item, &a.verdict, &exp); err != nil {
			return nil, err
		}
		if exp != nil {
			a.expected, a.hasExpected = *exp, true
		}
		all = append(all, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return computeReliability(all), nil
}

func computeReliability(all []answer) []LabelerReliability {
	type key struct{ labeler, item string }
	ordinary := map[key]string{}
	doubles := map[string]map[string]string{}
	metrics := map[string]*reliability.Metrics{}
	get := func(l string) *reliability.Metrics {
		if m, ok := metrics[l]; ok {
			return m
		}
		m := &reliability.Metrics{}
		metrics[l] = m
		return m
	}
	for _, a := range all {
		if a.kind == "ordinary" {
			ordinary[key{a.labeler, a.item}] = a.verdict
		}
	}
	for _, a := range all {
		m := get(a.labeler)
		switch a.kind {
		case "gold":
			if a.hasExpected {
				m.GoldAnswers++
				if a.verdict == a.expected {
					m.GoldCorrect++
				}
			}
		case "repeat":
			if first, ok := ordinary[key{a.labeler, a.item}]; ok {
				m.RepeatPairs++
				if first == a.verdict {
					m.RepeatEqual++
				}
			}
		case "double":
			m.SharedDoubles++
			if doubles[a.item] == nil {
				doubles[a.item] = map[string]string{}
			}
			doubles[a.item][a.labeler] = a.verdict
		}
	}
	for l, m := range metrics {
		mine, theirs := map[string][]string{}, map[string][]string{}
		for _, byLabeler := range doubles {
			v, ok := byLabeler[l]
			if !ok {
				continue
			}
			for other, ov := range byLabeler {
				if other != l {
					mine[other] = append(mine[other], v)
					theirs[other] = append(theirs[other], ov)
				}
			}
		}
		for other := range mine {
			if k, ok := reliability.CohenKappa(mine[other], theirs[other]); ok && (m.Kappa == nil || k < *m.Kappa) {
				kk := k
				m.Kappa = &kk
			}
		}
	}
	out := make([]LabelerReliability, 0, len(metrics))
	for l, m := range metrics {
		out = append(out, LabelerReliability{LabelerID: l, Metrics: *m})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LabelerID < out[j].LabelerID })
	return out
}
