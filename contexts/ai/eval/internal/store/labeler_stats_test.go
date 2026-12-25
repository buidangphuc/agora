package store_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

func TestLabelerStatsFeedTheReliabilityView_EO21(t *testing.T) {
	p := poolDB(t)
	st := store.New(p)
	ctx := context.Background()
	items := append(mkItems(20, "ordinary", "o", true, ""), mkItems(4, "gold", "g", true, "pass")...)
	id, err := st.CreateBatch(ctx, store.NewBatch{
		Size: 20, Criterion: "relevance", Audience: "synthetic", Features: []string{"price"}, GoldRatio: 0.2,
	}, items)
	if err != nil {
		t.Fatal(err)
	}
	for _, lab := range []string{"lab-a", "lab-b"} {
		if _, err := st.NextTask(ctx, lab, store.ViewerLabeler); err != nil {
			t.Fatal(err)
		}
	}
	wrong := map[string]int{"lab-a": 0, "lab-b": 2}
	for lab, misses := range wrong {
		if _, err := p.Exec(ctx, `
INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, mode, source)
SELECT t.task_id, t.item_id, t.labeler_id, i.trace_id, 'relevance',
       CASE WHEN row_number() OVER (ORDER BY t.task_id) <= $3 THEN 'fail' ELSE 'pass' END, 'blind', 'batch'
FROM eval_tasks t JOIN eval_items i ON i.item_id = t.item_id
WHERE t.batch_id = $1::uuid AND t.labeler_id = $2 AND t.kind = 'gold'`, id, lab, misses); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		`UPDATE eval_labels SET labeler_id = 'erased-0001' WHERE labeler_id = 'lab-b'`,
		`UPDATE eval_tasks SET labeler_id = 'erased-0001' WHERE labeler_id = 'lab-b'`,
	} {
		if _, err := p.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	if err := st.RefreshLabelerStats(ctx, "stats-key", reliability.DefaultThresholds()); err != nil {
		t.Fatalf("RefreshLabelerStats: %v", err)
	}

	m := hmac.New(sha256.New, []byte("stats-key"))
	m.Write([]byte("lab-a"))
	want := map[string]float64{hex.EncodeToString(m.Sum(nil))[:16]: 1.0, "erased": 0.5}
	ro := readOnly(t, p)
	rows, err := ro.Query(ctx, `SELECT labeler_pseudonym, gold_accuracy FROM eval_dash.labeler_reliability`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]float64{}
	n := 0
	for rows.Next() {
		var pseudo string
		var acc float64
		if err := rows.Scan(&pseudo, &acc); err != nil {
			t.Fatal(err)
		}
		got[pseudo] = acc
		n++
	}
	if n != 2 || len(got) != 2 || got["erased"] != want["erased"] {
		t.Fatalf("view rows = %v (%d rows), want %v", got, n, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("gold_accuracy[%s] = %v, want %v", k, got[k], v)
		}
	}

	if err := st.RefreshLabelerStats(ctx, "stats-key", reliability.DefaultThresholds()); err != nil {
		t.Fatal(err)
	}
	var total int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM eval_labeler_stats`).Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 2 {
		t.Errorf("eval_labeler_stats holds %d rows after a second refresh, want 2", total)
	}

	for _, q := range []string{
		`UPDATE eval_labels SET labeler_id = 'erased-0002' WHERE labeler_id = 'lab-a'`,
		`UPDATE eval_tasks SET labeler_id = 'erased-0002' WHERE labeler_id = 'lab-a'`,
	} {
		if _, err := p.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.RefreshLabelerStats(ctx, "stats-key", reliability.DefaultThresholds()); err != nil {
		t.Fatal(err)
	}
	var erasedRows, others int
	var low, high float64
	if err := ro.QueryRow(ctx, `SELECT count(*) FILTER (WHERE labeler_pseudonym = 'erased'), count(*) FILTER (WHERE labeler_pseudonym <> 'erased'),
min(gold_accuracy), max(gold_accuracy) FROM eval_dash.labeler_reliability`).Scan(&erasedRows, &others, &low, &high); err != nil {
		t.Fatal(err)
	}
	if erasedRows != 2 || others != 0 || low != 0.5 || high != 1.0 {
		t.Errorf("after both erasures: erased=%d others=%d accuracy %v..%v, want 2 erased rows at 0.5 and 1.0", erasedRows, others, low, high)
	}
}
