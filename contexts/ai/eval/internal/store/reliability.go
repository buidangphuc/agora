package store

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
)

type LabelerReliability struct {
	LabelerID string
	Metrics   reliability.Metrics
}

type answer struct {
	labeler, item     string
	kind              code.ItemKind
	verdict, expected code.Verdict
	hasExpected       bool
}

func (s *Store) LabelerReliability(ctx context.Context) ([]LabelerReliability, error) {
	rows, err := s.pool.Query(ctx, `
SELECT t.labeler_id, t.kind, t.item_id::text, l.verdict, i.expected_verdict
FROM eval_tasks t
JOIN eval_labels l ON l.task_id = t.task_id
JOIN eval_items i ON i.item_id = t.item_id
WHERE t.kind = ANY($1)
   OR (t.kind = $2 AND EXISTS (
        SELECT 1 FROM eval_tasks r WHERE r.item_id = t.item_id AND r.labeler_id = t.labeler_id AND r.kind = $3))`,
		[]string{string(code.ItemGold), string(code.ItemRepeat), string(code.ItemDouble)}, code.ItemOrdinary, code.ItemRepeat)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []answer
	for rows.Next() {
		var a answer
		var exp *code.Verdict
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
	ordinary := map[key]code.Verdict{}
	doubles := map[string]map[string]code.Verdict{}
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
		if a.kind == code.ItemOrdinary {
			ordinary[key{a.labeler, a.item}] = a.verdict
		}
	}
	for _, a := range all {
		m := get(a.labeler)
		switch a.kind {
		case code.ItemGold:
			if a.hasExpected {
				m.GoldAnswers++
				if a.verdict == a.expected {
					m.GoldCorrect++
				}
			}
		case code.ItemRepeat:
			if first, ok := ordinary[key{a.labeler, a.item}]; ok {
				m.RepeatPairs++
				if first == a.verdict {
					m.RepeatEqual++
				}
			}
		case code.ItemDouble:
			m.SharedDoubles++
			if doubles[a.item] == nil {
				doubles[a.item] = map[string]code.Verdict{}
			}
			doubles[a.item][a.labeler] = a.verdict
		}
	}
	for l, m := range metrics {
		mine, theirs := map[string][]code.Verdict{}, map[string][]code.Verdict{}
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

func statsPseudonym(key, labeler string) string {
	if strings.HasPrefix(labeler, "erased-") {
		return "erased"
	}
	m := hmac.New(sha256.New, []byte(key))
	m.Write([]byte(labeler))
	return hex.EncodeToString(m.Sum(nil))[:16]
}

func optional(v float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	return &v
}

func (s *Store) RefreshLabelerStats(ctx context.Context, pseudonymKey string, th reliability.Thresholds) error {
	all, err := s.LabelerReliability(ctx)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	rows, err := s.pool.Query(ctx, `SELECT labeler_id, count(*) FROM eval_labels WHERE source = $1 GROUP BY 1`, code.SourceBatch)
	if err != nil {
		return err
	}
	for rows.Next() {
		var l string
		var n int
		if err := rows.Scan(&l, &n); err != nil {
			rows.Close()
			return err
		}
		counts[l] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM eval_labeler_stats`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM eval_labeler_weights`); err != nil {
		return err
	}
	for _, l := range all {
		if _, err := tx.Exec(ctx, `
INSERT INTO eval_labeler_stats (labeler_pseudonym, gold_accuracy, self_consistency, kappa, n_labels, weight)
VALUES ($1, $2, $3, $4, $5, $6)`,
			statsPseudonym(pseudonymKey, l.LabelerID), optional(l.Metrics.GoldAccuracy()), optional(l.Metrics.SelfConsistency()),
			l.Metrics.Kappa, counts[l.LabelerID], reliability.Weight(l.Metrics, th)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO eval_labeler_weights (labeler_id, weight) VALUES ($1, $2)`,
			l.LabelerID, reliability.Weight(l.Metrics, th)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
