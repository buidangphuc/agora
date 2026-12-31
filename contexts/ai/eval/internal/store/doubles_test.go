package store_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
)

func poolDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return openPool(t, testkit.MigratedDB(t).App)
}

func openPool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func readOnly(t *testing.T, pool *pgxpool.Pool) *pgx.Conn {
	t.Helper()
	cfg := pool.Config().ConnConfig
	cfg.User, cfg.Password = "eval_ro", "eval_ro_local"
	c, err := pgx.ConnectConfig(context.Background(), cfg)
	if err != nil {
		t.Fatalf("connect as eval_ro: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func mkItems(n int, kind code.ItemKind, prefix string, synthetic bool, expected code.Verdict) []store.NewItem {
	out := make([]store.NewItem, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, store.NewItem{
			TraceID: fmt.Sprintf("%s-%d", prefix, i), Kind: kind, Synthetic: synthetic, Expected: expected,
			Question: "q", Answer: "a", Context: "c",
		})
	}
	return out
}

func queueKind(t *testing.T, p *pgxpool.Pool, batch, labeler, kind string) []string {
	t.Helper()
	rows, err := p.Query(context.Background(),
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

func doubleBatch(t *testing.T, st *store.Store) string {
	t.Helper()
	items := append(mkItems(50, "ordinary", "o", true, ""), mkItems(10, "double", "d", true, "")...)
	id, err := st.CreateBatch(context.Background(), store.NewBatch{
		Size: 50, Criterion: "relevance", Audience: "synthetic", Features: []string{"price"}, DoubleRatio: 0.2,
	}, items)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestEveryLabelerQueueHoldsAllDoublesOnce_EC05(t *testing.T) {
	p := poolDB(t)
	st := store.New(p)
	id := doubleBatch(t, st)
	ctx := context.Background()
	if _, err := st.NextTask(ctx, "lab-a", store.ViewerLabeler); err != nil {
		t.Fatal(err)
	}
	if _, err := st.NextTask(ctx, "lab-b", store.ViewerLabeler); err != nil {
		t.Fatal(err)
	}
	a := queueKind(t, p, id, "lab-a", "double")
	b := queueKind(t, p, id, "lab-b", "double")
	if len(a) != 10 || !slices.Equal(a, b) {
		t.Fatalf("lab-a doubles %v, lab-b doubles %v, want the same 10", a, b)
	}
	r, err := st.BatchReport(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if r.ShortfallDouble != 0 {
		t.Fatalf("ShortfallDouble = %d, want 0", r.ShortfallDouble)
	}
}

func TestSingleQueueReportsDoubleShortfall_EC19(t *testing.T) {
	p := poolDB(t)
	st := store.New(p)
	id := doubleBatch(t, st)
	ctx := context.Background()
	tv, err := st.NextTask(ctx, "lab-a", store.ViewerLabeler)
	if err != nil {
		t.Fatal(err)
	}
	if tv.Remaining != 60 {
		t.Fatalf("Remaining = %d, want 60", tv.Remaining)
	}
	r, err := st.BatchReport(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if r.ShortfallDouble != 10 {
		t.Fatalf("ShortfallDouble = %d, want 10", r.ShortfallDouble)
	}
}

func TestLateQueueGetsSameDoubles_EC22(t *testing.T) {
	p := poolDB(t)
	st := store.New(p)
	id := doubleBatch(t, st)
	ctx := context.Background()
	if _, err := st.NextTask(ctx, "lab-a", store.ViewerLabeler); err != nil {
		t.Fatal(err)
	}
	if _, err := st.NextTask(ctx, "lab-late", store.ViewerLabeler); err != nil {
		t.Fatal(err)
	}
	a := queueKind(t, p, id, "lab-a", "double")
	late := queueKind(t, p, id, "lab-late", "double")
	if len(a) != 10 || !slices.Equal(a, late) {
		t.Fatalf("lab-a doubles %v, late doubles %v", a, late)
	}
}

func TestRealOnlyBatchHasNoDoubles_EC25(t *testing.T) {
	p := poolDB(t)
	st := store.New(p)
	ctx := context.Background()
	id, err := st.CreateBatch(ctx, store.NewBatch{
		Size: 50, Criterion: "relevance", Audience: "real", Features: []string{"price"}, DoubleRatio: 0.2,
	}, mkItems(50, "ordinary", "r", false, ""))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.NextTask(ctx, "adm-1", store.ViewerAdmin); err != nil {
		t.Fatal(err)
	}
	if got := queueKind(t, p, id, "adm-1", "double"); len(got) != 0 {
		t.Fatalf("queue holds %d double tasks, want 0", len(got))
	}
	r, err := st.BatchReport(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if r.ShortfallDouble != 0 {
		t.Fatalf("ShortfallDouble = %d, want 0", r.ShortfallDouble)
	}
}

func TestShortfallGoldZeroUntilQueueBuilt_EC26(t *testing.T) {
	p := poolDB(t)
	st := store.New(p)
	ctx := context.Background()
	items := append(mkItems(100, "ordinary", "o", true, ""), mkItems(4, "gold", "g", true, "pass")...)
	id, err := st.CreateBatch(ctx, store.NewBatch{
		Size: 100, Criterion: "relevance", Audience: "synthetic", Features: []string{"price"}, GoldRatio: 0.1,
	}, items)
	if err != nil {
		t.Fatal(err)
	}
	r, err := st.BatchReport(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if r.ShortfallGold != 0 {
		t.Fatalf("ShortfallGold before a queue = %d, want 0", r.ShortfallGold)
	}
	if _, err := st.NextTask(ctx, "lab-a", store.ViewerLabeler); err != nil {
		t.Fatal(err)
	}
	if got := queueKind(t, p, id, "lab-a", "gold"); len(got) != 4 {
		t.Fatalf("queue holds %d gold tasks, want 4", len(got))
	}
	r, err = st.BatchReport(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if r.ShortfallGold != 6 {
		t.Fatalf("ShortfallGold after a queue = %d, want 6", r.ShortfallGold)
	}
}
