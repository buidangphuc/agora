package agreement_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/agreement"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
)

var day1 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func lab(source code.LabelSource, verdict code.Verdict, w float64) agreement.Label {
	return agreement.Label{Source: source, Verdict: verdict, Weight: w}
}

func item(judge string, jv code.Verdict, at time.Time, ls ...agreement.Label) agreement.Item {
	return agreement.Item{Judge: judge, Verdict: jv, TraceTime: at, Labels: ls}
}

func find(t *testing.T, rows []agreement.Row, judge, day string) agreement.Row {
	t.Helper()
	for _, r := range rows {
		if r.Judge == judge && r.Day == day {
			return r
		}
	}
	t.Fatalf("no row for %s %s in %+v", judge, day, rows)
	return agreement.Row{}
}

func near(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s unset, want %v", name, want)
	}
	if math.Abs(*got-want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", name, *got, want)
	}
}

func TestPrecisionAndRecall_EJ01(t *testing.T) {
	var items []agreement.Item
	add := func(n int, jv, hv code.Verdict) {
		for i := 0; i < n; i++ {
			items = append(items, item("relevance", jv, day1, lab("batch", hv, 1)))
		}
	}
	add(8, "fail", "fail")
	add(2, "fail", "pass")
	add(4, "pass", "fail")
	add(4, "pass", "pass")
	r := find(t, agreement.Compute(items), "relevance", "2026-12-01")
	near(t, "precision_fail", r.PrecisionFail, 0.8)
	near(t, "recall_fail", r.RecallFail, 8.0/12.0)
	if r.Compared != 18 {
		t.Fatalf("compared = %d, want 18", r.Compared)
	}
}

func TestWeightedConsensus_EJ02(t *testing.T) {
	var weighted, withZero []agreement.Item
	for i := 0; i < 6; i++ {
		jv, hv := code.VerdictFail, code.VerdictFail
		if i%3 == 0 {
			jv = "pass"
		}
		if i%2 == 0 {
			hv = "pass"
		}
		weighted = append(weighted, item("safety_scope", jv, day1, lab("batch", hv, 1)))
		withZero = append(withZero, item("safety_scope", jv, day1, lab("batch", hv, 1), lab("batch", map[code.Verdict]code.Verdict{"pass": "fail", "fail": "pass"}[hv], 0)))
	}
	a := find(t, agreement.Compute(weighted), "safety_scope", "2026-12-01")
	b := find(t, agreement.Compute(withZero), "safety_scope", "2026-12-01")
	if a.Compared != b.Compared {
		t.Fatalf("compared %d vs %d", a.Compared, b.Compared)
	}
	if (a.PrecisionFail == nil) != (b.PrecisionFail == nil) || (a.RecallFail == nil) != (b.RecallFail == nil) {
		t.Fatalf("set-ness differs: %+v vs %+v", a, b)
	}
	if a.PrecisionFail != nil {
		near(t, "precision_fail", b.PrecisionFail, *a.PrecisionFail)
	}
	if a.RecallFail != nil {
		near(t, "recall_fail", b.RecallFail, *a.RecallFail)
	}
}

func TestOnlyWeightZeroLabelsExcludesItem_EJ02(t *testing.T) {
	items := []agreement.Item{
		item("relevance", "fail", day1, lab("batch", "fail", 0)),
		item("relevance", "fail", day1, lab("batch", "fail", 1)),
	}
	r := find(t, agreement.Compute(items), "relevance", "2026-12-01")
	if r.Compared != 1 {
		t.Fatalf("compared = %d, want 1", r.Compared)
	}
}

func TestConsensusHalfWeightIsNotFail_EJ02(t *testing.T) {
	items := []agreement.Item{
		item("relevance", "fail", day1, lab("batch", "fail", 1), lab("batch", "pass", 1)),
		item("relevance", "fail", day1, lab("batch", "fail", 1), lab("batch", "fail", 1), lab("batch", "pass", 1)),
	}
	r := find(t, agreement.Compute(items), "relevance", "2026-12-01")
	near(t, "precision_fail", r.PrecisionFail, 0.5)
	near(t, "recall_fail", r.RecallFail, 1)
}

func TestConsensusBatchAndModeratorOnly_EJ13(t *testing.T) {
	items := []agreement.Item{
		item("relevance", "pass", day1, lab("batch", "pass", 1), lab("buyer_thumb", "fail", 1), lab("behaviour", "fail", 1)),
		item("relevance", "fail", day1, lab("moderator_review", "fail", 1)),
	}
	r := find(t, agreement.Compute(items), "relevance", "2026-12-01")
	if r.Compared != 2 {
		t.Fatalf("compared = %d, want 2", r.Compared)
	}
	near(t, "precision_fail", r.PrecisionFail, 1)
	near(t, "recall_fail", r.RecallFail, 1)
}

func TestCovertOnlyItemIsExcluded_EJ13(t *testing.T) {
	items := []agreement.Item{
		item("relevance", "fail", day1, lab("buyer_thumb", "fail", 1), lab("behaviour", "fail", 1)),
	}
	r := find(t, agreement.Compute(items), "relevance", "2026-12-01")
	if r.Compared != 0 || r.PrecisionFail != nil || r.RecallFail != nil {
		t.Fatalf("row = %+v", r)
	}
}

func TestEmptyAgreement_EJ03(t *testing.T) {
	items := []agreement.Item{
		item("groundedness", "fail", day1),
		item("groundedness", "pass", day1),
	}
	rows := agreement.Compute(items)
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	r := find(t, rows, "groundedness", "2026-12-01")
	if r.Compared != 0 || r.PrecisionFail != nil || r.RecallFail != nil {
		t.Fatalf("row = %+v", r)
	}
}

func TestNoJudgeFailLeavesPrecisionUnset_EJ03(t *testing.T) {
	items := []agreement.Item{item("relevance", "pass", day1, lab("batch", "fail", 1))}
	r := find(t, agreement.Compute(items), "relevance", "2026-12-01")
	if r.Compared != 1 || r.PrecisionFail != nil {
		t.Fatalf("row = %+v", r)
	}
	near(t, "recall_fail", r.RecallFail, 0)
}

func TestJudgesReportedSeparately_EJ04(t *testing.T) {
	items := []agreement.Item{
		item("relevance", "fail", day1, lab("batch", "fail", 1)),
		item("language_tone", "pass", day1, lab("batch", "fail", 1)),
	}
	rows := agreement.Compute(items)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	near(t, "relevance recall", find(t, rows, "relevance", "2026-12-01").RecallFail, 1)
	near(t, "tone recall", find(t, rows, "language_tone", "2026-12-01").RecallFail, 0)
}

func TestDayBucketIsTraceTimestampUTC_EJ11(t *testing.T) {
	late := time.Date(2026, 11, 29, 23, 59, 59, 0, time.UTC)
	early := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	items := []agreement.Item{
		item("relevance", "fail", late, lab("batch", "fail", 1)),
		item("relevance", "fail", early, lab("batch", "fail", 1)),
	}
	rows := agreement.Compute(items)
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	if find(t, rows, "relevance", "2026-11-29").Compared != 1 || find(t, rows, "relevance", "2026-11-30").Compared != 1 {
		t.Fatalf("rows = %+v", rows)
	}
}

func TestDayBucketConvertsOffsetsToUTC_EJ11(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	at := time.Date(2026, 11, 30, 5, 0, 0, 0, loc)
	rows := agreement.Compute([]agreement.Item{item("relevance", "fail", at, lab("batch", "fail", 1))})
	if r := find(t, rows, "relevance", "2026-11-29"); r.Compared != 1 {
		t.Fatalf("row = %+v", r)
	}
}

func TestRowsOrderedByJudgeThenDay_EJ04(t *testing.T) {
	var items []agreement.Item
	for _, j := range []string{"safety_scope", "relevance"} {
		for d := 3; d >= 1; d-- {
			items = append(items, item(j, "fail", time.Date(2026, 12, d, 9, 0, 0, 0, time.UTC), lab("batch", "fail", 1)))
		}
	}
	rows := agreement.Compute(items)
	var got []string
	for _, r := range rows {
		got = append(got, r.Judge+"/"+r.Day)
	}
	want := []string{"relevance/2026-12-01", "relevance/2026-12-02", "relevance/2026-12-03", "safety_scope/2026-12-01", "safety_scope/2026-12-02", "safety_scope/2026-12-03"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("order = %v", got)
	}
}
