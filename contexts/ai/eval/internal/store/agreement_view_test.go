package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/agreement"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

func mustExec(t *testing.T, p *pgxpool.Pool, q string, args ...any) {
	t.Helper()
	if _, err := p.Exec(context.Background(), q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func labelTask(t *testing.T, p *pgxpool.Pool, batch, trace, labeler, kind, expected, verdict string) {
	t.Helper()
	ctx := context.Background()
	var item, task string
	var exp any
	if expected != "" {
		exp = expected
	}
	if err := p.QueryRow(ctx, `INSERT INTO eval_items (batch_id, trace_id, kind, question, answer, synthetic, expected_verdict)
VALUES ($1::uuid, $2, $3, 'q', 'a', true, $4) RETURNING item_id::text`, batch, trace, kind, exp).Scan(&item); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `INSERT INTO eval_tasks (batch_id, item_id, labeler_id, kind, position)
VALUES ($1::uuid, $2::uuid, $3, $4, 1) RETURNING task_id::text`, batch, item, labeler, kind).Scan(&task); err != nil {
		t.Fatal(err)
	}
	mustExec(t, p, `INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, mode, source)
VALUES ($1::uuid, $2::uuid, $3, $4, 'relevance', $5, 'blind', 'batch')`, task, item, labeler, trace, verdict)
}

func apiAgreement(t *testing.T, st *store.Store, day time.Time) []agreement.Row {
	t.Helper()
	ctx := context.Background()
	raw, err := st.AgreementItems(ctx, day, day.AddDate(0, 0, 1), "relevance")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := st.LabelerReliability(ctx)
	if err != nil {
		t.Fatal(err)
	}
	weights := map[string]float64{}
	for _, l := range stats {
		weights[l.LabelerID] = reliability.Weight(l.Metrics, reliability.DefaultThresholds())
	}
	var items []agreement.Item
	for _, it := range raw {
		ai := agreement.Item{Judge: it.Judge, Verdict: it.Verdict, TraceTime: it.TraceTime}
		for _, l := range it.Labels {
			w, ok := weights[l.Labeler]
			if !ok {
				w = 1
			}
			ai.Labels = append(ai.Labels, agreement.Label{Source: l.Source, Verdict: l.Verdict, Weight: w})
		}
		items = append(items, ai)
	}
	return agreement.Compute(items)
}

func TestAgreementViewUsesWeightedConsensus(t *testing.T) {
	p := poolDB(t)
	st := store.New(p)
	ctx := context.Background()
	day := time.Now().UTC().Truncate(24 * time.Hour)
	var batch string
	if err := p.QueryRow(ctx, `INSERT INTO eval_batches (size, criterion, audience) VALUES (10, 'relevance', 'synthetic') RETURNING batch_id::text`).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		labelTask(t, p, batch, fmt.Sprintf("gold-%d", i), "lab-zero", "gold", "pass", "fail")
	}
	mustExec(t, p, `INSERT INTO eval_trace_snapshots (trace_id, tags, feature, trace_ts) VALUES ('agr-1', '{assistant,synthetic}', 'price', $1)`, day.Add(time.Hour))
	mustExec(t, p, `INSERT INTO eval_judge_scores (trace_id, judge, criterion, verdict) VALUES ('agr-1', 'relevance', 'relevance', 'fail')`)
	labelTask(t, p, batch, "agr-1", "lab-one", "ordinary", "", "pass")
	labelTask(t, p, batch, "agr-1", "lab-zero", "ordinary", "", "fail")

	if err := st.RefreshLabelerStats(ctx, "stats-key", reliability.DefaultThresholds()); err != nil {
		t.Fatalf("RefreshLabelerStats: %v", err)
	}

	api := apiAgreement(t, st, day)
	if len(api) != 1 || api[0].PrecisionFail == nil || *api[0].PrecisionFail != 0 || api[0].RecallFail != nil || api[0].Compared != 1 {
		t.Fatalf("api rows = %+v, want precision 0, no recall, compared 1", api)
	}

	var ts time.Time
	var precision, recall *float64
	var n int64
	if err := readOnly(t, p).QueryRow(ctx, `SELECT ts, fail_precision, fail_recall, n_traces FROM eval_dash.judge_human_agreement WHERE judge = 'relevance'`).Scan(&ts, &precision, &recall, &n); err != nil {
		t.Fatalf("view row: %v", err)
	}
	switch {
	case precision == nil:
		t.Errorf("fail_precision = NULL, want 0 (weight-0 FAIL label ignored)")
	case *precision != 0:
		t.Errorf("fail_precision = %v, want 0 (weight-0 FAIL label ignored)", *precision)
	}
	if recall != nil {
		t.Errorf("fail_recall = %v, want NULL (no human fail)", *recall)
	}
	if n != int64(api[0].Compared) {
		t.Errorf("n_traces = %d, want %d (API compared)", n, api[0].Compared)
	}
	if !ts.Equal(day) {
		t.Errorf("ts = %v, want trace day %v", ts, day)
	}
}

func TestAgreementViewMatchesAPIWithoutReliabilityStats(t *testing.T) {
	p := poolDB(t)
	st := store.New(p)
	ctx := context.Background()
	day := time.Now().UTC().Truncate(24 * time.Hour)
	var batch string
	if err := p.QueryRow(ctx, `INSERT INTO eval_batches (size, criterion, audience) VALUES (10, 'relevance', 'synthetic') RETURNING batch_id::text`).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct{ judge, a, b, c string }{
		{"fail", "fail", "fail", "pass"},
		{"fail", "pass", "pass", "fail"},
		{"pass", "fail", "fail", "pass"},
	} {
		trace := fmt.Sprintf("agr-%d", i)
		mustExec(t, p, `INSERT INTO eval_trace_snapshots (trace_id, tags, feature, trace_ts) VALUES ($1, '{assistant,synthetic}', 'price', $2)`, trace, day.Add(time.Hour))
		mustExec(t, p, `INSERT INTO eval_judge_scores (trace_id, judge, criterion, verdict) VALUES ($1, 'relevance', 'relevance', $2)`, trace, c.judge)
		labelTask(t, p, batch, trace, "lab-a", "ordinary", "", c.a)
		labelTask(t, p, batch, trace, "lab-b", "ordinary", "", c.b)
		labelTask(t, p, batch, trace, "lab-c", "ordinary", "", c.c)
	}
	if err := st.RefreshLabelerStats(ctx, "stats-key", reliability.DefaultThresholds()); err != nil {
		t.Fatal(err)
	}
	api := apiAgreement(t, st, day)
	if len(api) != 1 || api[0].PrecisionFail == nil || api[0].RecallFail == nil {
		t.Fatalf("api rows = %+v", api)
	}
	var precision, recall float64
	var n int64
	if err := readOnly(t, p).QueryRow(ctx, `SELECT fail_precision, fail_recall, n_traces FROM eval_dash.judge_human_agreement WHERE judge = 'relevance'`).Scan(&precision, &recall, &n); err != nil {
		t.Fatal(err)
	}
	if precision != *api[0].PrecisionFail || recall != *api[0].RecallFail || n != int64(api[0].Compared) {
		t.Errorf("view = (%v, %v, %d), api = (%v, %v, %d)", precision, recall, n, *api[0].PrecisionFail, *api[0].RecallFail, api[0].Compared)
	}
}
