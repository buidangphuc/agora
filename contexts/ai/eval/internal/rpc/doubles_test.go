package rpc_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func doubleReq(size int32, aud evalv1.Audience, ratio float64, feats ...string) *evalv1.CreateBatchRequest {
	r := req(size, aud, feats...)
	r.DoubleRatio = ratio
	return r
}

func batchItemIDs(t *testing.T, pool *pgxpool.Pool, batch, kind string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT item_id::text FROM eval_items WHERE batch_id = $1::uuid AND kind = $2 ORDER BY item_id`, batch, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func queueItemIDs(t *testing.T, pool *pgxpool.Pool, batch, labeler, kind string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		`SELECT item_id::text FROM eval_tasks WHERE batch_id = $1::uuid AND labeler_id = $2 AND kind = $3 ORDER BY item_id`, batch, labeler, kind)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func seedGold(t *testing.T, pool *pgxpool.Pool, batch string, n int) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
INSERT INTO eval_items (batch_id, trace_id, kind, synthetic, question, answer, cards, context, expected_verdict)
SELECT $1::uuid, 'gold-' || g, 'gold', true, 'gold q ' || g, 'gold a ' || g, '[]'::jsonb, 'ctx', 'pass'
FROM generate_series(1, $2) g`, batch, n)
	if err != nil {
		t.Fatalf("seed gold: %v", err)
	}
}

func TestCreateBatchFixesDoubleItems_EC22(t *testing.T) {
	admin, _, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 20)...)
	id := create(t, admin, doubleReq(50, evalv1.Audience_AUDIENCE_SYNTHETIC, 0.2, "price"))
	doubles := batchItemIDs(t, pool, id, "double")
	if len(doubles) != 10 {
		t.Fatalf("double items fixed at creation = %d, want 10", len(doubles))
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid AND kind = 'ordinary'`, id); n != 50 {
		t.Fatalf("ordinary items = %d, want 50", n)
	}
	if n := count(t, pool, `
SELECT count(*) FROM eval_items d JOIN eval_items o ON o.batch_id = d.batch_id AND o.trace_id = d.trace_id AND o.kind = 'ordinary'
WHERE d.batch_id = $1::uuid AND d.kind = 'double'`, id); n != 0 {
		t.Fatalf("%d double items are also ordinary items, doubles must be extra", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid AND kind = 'double' AND NOT synthetic`, id); n != 0 {
		t.Fatalf("%d double items are not synthetic", n)
	}
}

func TestDoubleCountRoundsHalfUp_EC22(t *testing.T) {
	admin, _, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 20)...)
	id := create(t, admin, doubleReq(25, evalv1.Audience_AUDIENCE_SYNTHETIC, 0.1, "price"))
	if got := len(batchItemIDs(t, pool, id, "double")); got != 3 {
		t.Fatalf("double items for size 25 ratio 0.1 = %d, want 3", got)
	}
	id = create(t, admin, doubleReq(30, evalv1.Audience_AUDIENCE_SYNTHETIC, 0.0, "price"))
	if got := len(batchItemIDs(t, pool, id, "double")); got != 0 {
		t.Fatalf("double items for ratio 0 = %d, want 0", got)
	}
}

func TestTwoLabelersEachGetAllDoublesOnce_EC05(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 20)...)
	id := create(t, admin, doubleReq(50, evalv1.Audience_AUDIENCE_SYNTHETIC, 0.2, "price"))
	doubles := batchItemIDs(t, pool, id, "double")
	nextTask(labelerCtx("lab-a"), t, svc)
	nextTask(labelerCtx("lab-b"), t, svc)
	for _, lab := range []string{"lab-a", "lab-b"} {
		got := queueItemIDs(t, pool, id, lab, "double")
		if len(got) != 10 {
			t.Fatalf("%s queue holds %d double tasks, want 10", lab, len(got))
		}
		if !slices.Equal(got, doubles) {
			t.Fatalf("%s double items %v differ from the batch doubles %v", lab, got, doubles)
		}
	}
	if r := report(t, admin, id); r.GetShortfallDouble() != 0 {
		t.Fatalf("shortfall_double = %d, want 0", r.GetShortfallDouble())
	}
}

func TestSingleLabelerReportsDoubleShortfall_EC19(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 20)...)
	id := create(t, admin, doubleReq(50, evalv1.Audience_AUDIENCE_SYNTHETIC, 0.2, "price"))
	r := nextTask(labelerCtx("lab-a"), t, svc)
	if r.GetRemaining() != 60 {
		t.Fatalf("remaining = %d, want 60 (50 ordinary + 10 double)", r.GetRemaining())
	}
	if got := len(queueItemIDs(t, pool, id, "lab-a", "double")); got != 10 {
		t.Fatalf("queue holds %d double tasks, want 10", got)
	}
	if got := report(t, admin, id).GetShortfallDouble(); got != 10 {
		t.Fatalf("shortfall_double = %d, want 10", got)
	}
	nextTask(labelerCtx("lab-b"), t, svc)
	if got := report(t, admin, id).GetShortfallDouble(); got != 0 {
		t.Fatalf("shortfall_double after a second labeller = %d, want 0", got)
	}
}

func TestLateLabelerGetsSameDoubles_EC22(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 20)...)
	id := create(t, admin, doubleReq(50, evalv1.Audience_AUDIENCE_SYNTHETIC, 0.2, "price"))
	before := batchItemIDs(t, pool, id, "double")
	drain(labelerCtx("lab-a"), t, svc)
	after := batchItemIDs(t, pool, id, "double")
	if !slices.Equal(before, after) {
		t.Fatalf("double items changed after a queue was built: %v -> %v", before, after)
	}
	nextTask(labelerCtx("lab-b"), t, svc)
	a := queueItemIDs(t, pool, id, "lab-a", "double")
	b := queueItemIDs(t, pool, id, "lab-b", "double")
	if len(a) != 10 || !slices.Equal(a, b) {
		t.Fatalf("lab-a doubles %v, lab-b doubles %v, want the same 10", a, b)
	}
}

func TestRealOnlyBatchHasNoDoubles_EC25(t *testing.T) {
	admin, svc, pool, _ := lenv(t, realSeeds("price", 60)...)
	id := create(t, admin, doubleReq(50, evalv1.Audience_AUDIENCE_REAL, 0.2, "price"))
	if n := len(batchItemIDs(t, pool, id, "double")); n != 0 {
		t.Fatalf("real-only batch holds %d double items, want 0", n)
	}
	nextTask(adminCtx("adm-1"), t, svc)
	if n := count(t, pool, `SELECT count(*) FROM eval_tasks WHERE batch_id = $1::uuid AND kind = 'double'`, id); n != 0 {
		t.Fatalf("queue holds %d double tasks, want 0", n)
	}
	if got := report(t, admin, id).GetShortfallDouble(); got != 0 {
		t.Fatalf("shortfall_double = %d, want 0", got)
	}
}

func TestShortfallGoldZeroBeforeQueueThenReported_EC26(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 30)...)
	r := req(100, evalv1.Audience_AUDIENCE_SYNTHETIC, "price")
	r.GoldRatio = 0.1
	id := create(t, admin, r)
	seedGold(t, pool, id, 4)
	if got := report(t, admin, id).GetShortfallGold(); got != 0 {
		t.Fatalf("shortfall_gold before any queue = %d, want 0", got)
	}
	nextTask(labelerCtx("lab-a"), t, svc)
	if got := report(t, admin, id).GetShortfallGold(); got != 6 {
		t.Fatalf("shortfall_gold after a queue is built = %d, want 6", got)
	}
}

func TestMissingGoldPoolShrinksControlsAndIsReported_EC04(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 30)...)
	r := req(100, evalv1.Audience_AUDIENCE_SYNTHETIC, "price")
	r.GoldRatio = 0.1
	id := create(t, admin, r)
	seedGold(t, pool, id, 4)
	nextTask(labelerCtx("lab-a"), t, svc)
	if n := count(t, pool, `SELECT count(*) FROM eval_tasks WHERE batch_id = $1::uuid AND labeler_id = 'lab-a' AND kind = 'gold'`, id); n != 4 {
		t.Fatalf("queue holds %d gold tasks, want 4", n)
	}
	if got := report(t, admin, id).GetShortfallGold(); got != 6 {
		t.Fatalf("shortfall_gold = %d, want 6", got)
	}
}

func TestRatiosAreHonoured_EC01(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 40)...)
	r := req(100, evalv1.Audience_AUDIENCE_SYNTHETIC, "price")
	r.GoldRatio, r.RepeatRatio, r.DoubleRatio = 0.1, 0.1, 0.1
	id := create(t, admin, r)
	seedGold(t, pool, id, 30)
	ctx := labelerCtx("lab-a")
	first := nextTask(ctx, t, svc)
	if first.GetRemaining() != 130 {
		t.Fatalf("remaining = %d, want 130", first.GetRemaining())
	}
	drain(ctx, t, svc)
	rep := report(t, admin, id)
	if rep.GetOrdinaryDone() != 100 || rep.GetControlsDone() != 30 {
		t.Fatalf("ordinary_done=%d controls_done=%d, want 100 and 30", rep.GetOrdinaryDone(), rep.GetControlsDone())
	}
	for kind, want := range map[string]int{"ordinary": 100, "gold": 10, "repeat": 10, "double": 10} {
		if n := count(t, pool, `SELECT count(*) FROM eval_tasks WHERE batch_id = $1::uuid AND labeler_id = 'lab-a' AND kind = $2`, id, kind); n != want {
			t.Fatalf("%s tasks = %d, want %d", kind, n, want)
		}
	}
}
