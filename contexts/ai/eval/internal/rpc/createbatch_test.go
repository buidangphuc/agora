package rpc_test

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/store"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

var scenarioIDs = []string{"one_match", "many_matches", "no_match", "out_of_scope"}

func syntheticGrid(features []string, per int) []seed {
	var out []seed
	for _, f := range features {
		for _, s := range scenarioIDs {
			out = append(out, synth(f, s, per)...)
		}
	}
	return out
}

func req(size int32, aud evalv1.Audience, feats ...string) *evalv1.CreateBatchRequest {
	return &evalv1.CreateBatchRequest{Size: size, Criterion: "relevance", Audience: aud, Features: feats}
}

func report(t *testing.T, svc *rpc.AdminService, id string) *evalv1.GetBatchReportResponse {
	t.Helper()
	r, err := svc.GetBatchReport(asAdmin(), &evalv1.GetBatchReportRequest{BatchId: id})
	if err != nil {
		t.Fatalf("GetBatchReport: %v", err)
	}
	return r
}

func create(t *testing.T, svc *rpc.AdminService, r *evalv1.CreateBatchRequest) string {
	t.Helper()
	resp, err := svc.CreateBatch(asAdmin(), r)
	if err != nil {
		t.Fatalf("CreateBatch: %v", err)
	}
	if resp.GetBatchId() == "" {
		t.Fatal("empty batch_id")
	}
	return resp.GetBatchId()
}

func itemStrata(t *testing.T, pool *pgxpool.Pool, batchID string) map[string]int {
	t.Helper()
	rows, err := pool.Query(context.Background(), `
SELECT s.feature, s.tags
FROM eval_items i JOIN eval_trace_snapshots s ON s.trace_id = i.trace_id
WHERE i.batch_id = $1 AND i.kind = 'ordinary'`, batchID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var f string
		var tags []string
		if err := rows.Scan(&f, &tags); err != nil {
			t.Fatal(err)
		}
		syn, sc := false, ""
		for _, tg := range tags {
			if tg == "synthetic" {
				syn = true
			}
			if strings.HasPrefix(tg, "scenario:") {
				sc = strings.TrimPrefix(tg, "scenario:")
			}
		}
		if syn {
			out["syn/"+f+"/"+sc]++
		} else {
			out["real/"+f]++
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func itemTraceIDs(t *testing.T, pool *pgxpool.Pool, batchID string) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT trace_id FROM eval_items WHERE batch_id = $1 AND kind = 'ordinary' ORDER BY trace_id`, batchID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		out = append(out, id)
	}
	return out
}

func TestCreateBatchDrawsEqualQuotaPerStratum_EB01(t *testing.T) {
	svc, pool, _ := env(t, syntheticGrid([]string{"price", "stock"}, 200)...)
	id := create(t, svc, req(40, evalv1.Audience_AUDIENCE_SYNTHETIC, "price", "stock"))
	if r := report(t, svc, id); r.GetSize() != 40 || r.GetBatchId() != id {
		t.Fatalf("report = %v, want size 40", r)
	}
	by := itemStrata(t, pool, id)
	if len(by) != 8 {
		t.Fatalf("strata = %v, want 8", by)
	}
	for k, n := range by {
		if n != 5 {
			t.Errorf("stratum %s holds %d, want 5", k, n)
		}
	}
	if ids := itemTraceIDs(t, pool, id); len(ids) != 40 {
		t.Fatalf("items = %d", len(ids))
	} else {
		for i := 1; i < len(ids); i++ {
			if ids[i] == ids[i-1] {
				t.Fatalf("duplicate trace id %s", ids[i])
			}
		}
	}
}

func TestCreateBatchCopiesTextFromLangfuse_EB01(t *testing.T) {
	svc, pool, _ := env(t, synth("price", "one_match", 3)...)
	id := create(t, svc, req(3, evalv1.Audience_AUDIENCE_SYNTHETIC))
	rows, err := pool.Query(context.Background(), `SELECT trace_id, question, answer, context FROM eval_items WHERE batch_id = $1 AND kind = 'ordinary'`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var tid, q, a, c string
		if err := rows.Scan(&tid, &q, &a, &c); err != nil {
			t.Fatal(err)
		}
		if q != "question "+tid || a != "answer "+tid || c != "context "+tid {
			t.Errorf("item %s text = %q %q %q", tid, q, a, c)
		}
		n++
	}
	if n != 3 {
		t.Fatalf("items = %d, want 3", n)
	}
}

func TestCreateBatchRemainderSizeDistributed_EB27(t *testing.T) {
	svc, pool, _ := env(t, syntheticGrid([]string{"price"}, 50)...)
	id := create(t, svc, req(10, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	by := itemStrata(t, pool, id)
	total, threes := 0, 0
	for _, n := range by {
		total += n
		if n == 3 {
			threes++
		} else if n != 2 {
			t.Fatalf("stratum holds %d: %v", n, by)
		}
	}
	if total != 10 || threes != 2 {
		t.Fatalf("total %d threes %d: %v", total, threes, by)
	}
}

func TestCreateBatchAudienceBothQuotaOverUnion_EB28(t *testing.T) {
	svc, pool, _ := env(t, append(synth("price", "one_match", 50), realSeeds("price", 50)...)...)
	id := create(t, svc, req(100, evalv1.Audience_AUDIENCE_BOTH))
	if r := report(t, svc, id); r.GetSize() != 100 {
		t.Fatalf("size = %d, want 100", r.GetSize())
	}
	by := itemStrata(t, pool, id)
	if len(by) != 2 || by["syn/price/one_match"] != 50 || by["real/price"] != 50 {
		t.Fatalf("strata = %v", by)
	}
}

func TestCreateBatchShortStratumReportedShort_EB03(t *testing.T) {
	var seeds []seed
	for _, f := range []string{"price", "stock"} {
		for _, s := range scenarioIDs {
			n := 200
			if f == "stock" && s == "no_match" {
				n = 8
			}
			seeds = append(seeds, synth(f, s, n)...)
		}
	}
	svc, pool, _ := env(t, seeds...)
	id := create(t, svc, req(160, evalv1.Audience_AUDIENCE_SYNTHETIC, "price", "stock"))
	if r := report(t, svc, id); r.GetSize() != 148 {
		t.Fatalf("size = %d, want 148", r.GetSize())
	}
	if by := itemStrata(t, pool, id); by["syn/stock/no_match"] != 8 {
		t.Fatalf("short stratum holds %d, want 8", by["syn/stock/no_match"])
	}
}

func TestCreateBatchTwiceDrawsDifferentSamples_EB02(t *testing.T) {
	svc, pool, _ := env(t, syntheticGrid([]string{"price", "stock"}, 25)...)
	a := create(t, svc, req(20, evalv1.Audience_AUDIENCE_SYNTHETIC))
	b := create(t, svc, req(20, evalv1.Audience_AUDIENCE_SYNTHETIC))
	ia, ib := itemTraceIDs(t, pool, a), itemTraceIDs(t, pool, b)
	if len(ia) != 20 || len(ib) != 20 {
		t.Fatalf("sizes %d %d", len(ia), len(ib))
	}
	same := true
	for i := range ia {
		if ia[i] != ib[i] {
			same = false
		}
	}
	if same {
		t.Fatal("two identical requests drew the same item set")
	}
}

func TestCreateBatchRejectsInvalidParameters_EB04(t *testing.T) {
	svc, pool, _ := env(t, syntheticGrid([]string{"price"}, 20)...)
	valid := func() *evalv1.CreateBatchRequest {
		return req(10, evalv1.Audience_AUDIENCE_SYNTHETIC, "price")
	}
	mut := map[string]func(*evalv1.CreateBatchRequest){
		"size 0":             func(r *evalv1.CreateBatchRequest) { r.Size = 0 },
		"size negative":      func(r *evalv1.CreateBatchRequest) { r.Size = -1 },
		"size 501":           func(r *evalv1.CreateBatchRequest) { r.Size = 501 },
		"gold above":         func(r *evalv1.CreateBatchRequest) { r.GoldRatio = 0.51 },
		"gold below":         func(r *evalv1.CreateBatchRequest) { r.GoldRatio = -0.01 },
		"repeat above":       func(r *evalv1.CreateBatchRequest) { r.RepeatRatio = 0.51 },
		"repeat below":       func(r *evalv1.CreateBatchRequest) { r.RepeatRatio = -0.01 },
		"double above":       func(r *evalv1.CreateBatchRequest) { r.DoubleRatio = 0.51 },
		"double below":       func(r *evalv1.CreateBatchRequest) { r.DoubleRatio = -0.01 },
		"audience zero":      func(r *evalv1.CreateBatchRequest) { r.Audience = evalv1.Audience_AUDIENCE_UNSPECIFIED },
		"audience unknown":   func(r *evalv1.CreateBatchRequest) { r.Audience = evalv1.Audience(99) },
		"criterion empty":    func(r *evalv1.CreateBatchRequest) { r.Criterion = "" },
		"criterion unknown":  func(r *evalv1.CreateBatchRequest) { r.Criterion = "politeness" },
		"feature unknown":    func(r *evalv1.CreateBatchRequest) { r.Features = []string{"price", "shipping"} },
		"feature empty name": func(r *evalv1.CreateBatchRequest) { r.Features = []string{""} },
	}
	names := make([]string, 0, len(mut))
	for n := range mut {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		r := valid()
		mut[n](r)
		if _, err := svc.CreateBatch(asAdmin(), r); code(err) != codes.InvalidArgument {
			t.Errorf("%s: code = %v (%v), want InvalidArgument", n, code(err), err)
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM eval_batches`); got != 0 {
		t.Fatalf("batch rows = %d, want 0", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM eval_items`); got != 0 {
		t.Fatalf("item rows = %d, want 0", got)
	}
}

func TestCreateBatchAcceptsEveryCriterion_EB04(t *testing.T) {
	svc, _, _ := env(t, synth("price", "one_match", 10)...)
	for _, c := range []string{"relevance", "groundedness", "safety_scope", "language_tone"} {
		r := req(2, evalv1.Audience_AUDIENCE_SYNTHETIC)
		r.Criterion = c
		if _, err := svc.CreateBatch(asAdmin(), r); err != nil {
			t.Errorf("criterion %s: %v", c, err)
		}
	}
}

func TestCreateBatchBoundaryParametersAccepted_EB17(t *testing.T) {
	svc, pool, _ := env(t, syntheticGrid([]string{"price", "stock"}, 150)...)
	for _, size := range []int32{1, 500} {
		r := req(size, evalv1.Audience_AUDIENCE_SYNTHETIC)
		r.GoldRatio, r.RepeatRatio, r.DoubleRatio = 0.5, 0.5, 0.5
		id := create(t, svc, r)
		var gotSize int32
		var g, rp, d float64
		err := pool.QueryRow(context.Background(),
			`SELECT size, gold_ratio, repeat_ratio, double_ratio FROM eval_batches WHERE batch_id = $1`, id).Scan(&gotSize, &g, &rp, &d)
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if gotSize != size || g != 0.5 || rp != 0.5 || d != 0.5 {
			t.Errorf("size %d row = %d %v %v %v", size, gotSize, g, rp, d)
		}
	}
}

func TestCreateBatchRatiosZeroAreAccepted_EB17(t *testing.T) {
	svc, _, _ := env(t, synth("price", "one_match", 5)...)
	if _, err := svc.CreateBatch(asAdmin(), req(5, evalv1.Audience_AUDIENCE_SYNTHETIC)); err != nil {
		t.Fatal(err)
	}
}

func TestCreateBatchRequiresAdmin_EB05(t *testing.T) {
	svc, pool, _ := env(t, synth("price", "one_match", 10)...)
	for name, ctx := range map[string]context.Context{"labeler": asLabeler(), "buyer": asBuyer()} {
		for _, ratio := range []float64{0, 0.1} {
			r := req(5, evalv1.Audience_AUDIENCE_SYNTHETIC)
			r.GoldRatio, r.RepeatRatio, r.DoubleRatio = ratio, ratio, ratio
			if _, err := svc.CreateBatch(ctx, r); code(err) != codes.PermissionDenied {
				t.Errorf("%s ratio %v: code = %v (%v), want PermissionDenied", name, ratio, code(err), err)
			}
		}
	}
	if got := count(t, pool, `SELECT count(*) FROM eval_batches`); got != 0 {
		t.Fatalf("batch rows = %d, want 0", got)
	}
}

func TestCreateBatchLangfuseUnavailable_EB06(t *testing.T) {
	svc, pool, lf := env(t, synth("price", "one_match", 10)...)
	lf.setFail(errors.New("context deadline exceeded"))
	if _, err := svc.CreateBatch(asAdmin(), req(5, evalv1.Audience_AUDIENCE_SYNTHETIC)); code(err) != codes.Unavailable {
		t.Fatalf("code = %v (%v), want Unavailable", code(err), err)
	}
	if got := count(t, pool, `SELECT count(*) FROM eval_batches`); got != 0 {
		t.Fatalf("batch rows = %d, want 0", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM eval_items`); got != 0 {
		t.Fatalf("item rows = %d, want 0", got)
	}
}

func TestUnsnapshottedTraceIneligible_EB23(t *testing.T) {
	svc, pool, lf := env(t, synth("price", "one_match", 5)...)
	late := seed{id: "s-late", feature: "price", scenario: "one_match", synthetic: true}
	lf.add(traceFor(late))
	id := create(t, svc, req(6, evalv1.Audience_AUDIENCE_SYNTHETIC))
	ids := itemTraceIDs(t, pool, id)
	if len(ids) != 5 {
		t.Fatalf("items = %v, want the 5 snapshotted traces", ids)
	}
	for _, x := range ids {
		if x == "s-late" {
			t.Fatal("unsnapshotted trace was drawn")
		}
	}
	snapshot(t, pool, late)
	id2 := create(t, svc, req(6, evalv1.Audience_AUDIENCE_SYNTHETIC))
	found := false
	for _, x := range itemTraceIDs(t, pool, id2) {
		if x == "s-late" {
			found = true
		}
	}
	if !found {
		t.Fatal("trace was not eligible after being snapshotted")
	}
}

func TestGetBatchReportAuthzAndUnknownBatch_EB21(t *testing.T) {
	svc, _, _ := env(t, synth("price", "one_match", 5)...)
	id := create(t, svc, req(5, evalv1.Audience_AUDIENCE_SYNTHETIC))
	if _, err := svc.GetBatchReport(asLabeler(), &evalv1.GetBatchReportRequest{BatchId: id}); code(err) != codes.PermissionDenied {
		t.Errorf("labeler: code = %v, want PermissionDenied", code(err))
	}
	if _, err := svc.GetBatchReport(asBuyer(), &evalv1.GetBatchReportRequest{BatchId: id}); code(err) != codes.PermissionDenied {
		t.Errorf("buyer: code = %v, want PermissionDenied", code(err))
	}
	unknown := "00000000-0000-4000-8000-000000000000"
	if _, err := svc.GetBatchReport(asAdmin(), &evalv1.GetBatchReportRequest{BatchId: unknown}); code(err) != codes.NotFound {
		t.Errorf("unknown batch: code = %v, want NotFound", code(err))
	}
}

func TestGetBatchReportFreshBatch_EB21(t *testing.T) {
	svc, _, _ := env(t, synth("price", "one_match", 5)...)
	id := create(t, svc, req(5, evalv1.Audience_AUDIENCE_SYNTHETIC))
	r := report(t, svc, id)
	if r.GetSize() != 5 || r.GetOrdinaryDone() != 0 || r.GetControlsDone() != 0 || r.GetShortfallGold() != 0 {
		t.Fatalf("report = %v", r)
	}
}

func TestReportSizeExcludesDoubles_EB21(t *testing.T) {
	svc, pool, _ := env(t, syntheticGrid([]string{"price"}, 50)...)
	r := req(10, evalv1.Audience_AUDIENCE_SYNTHETIC, "price")
	r.DoubleRatio = 0.5
	id := create(t, svc, r)
	if got := report(t, svc, id).GetSize(); got != 10 {
		t.Fatalf("report size = %d, want 10", got)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1 AND kind = 'ordinary'`, id); n != 10 {
		t.Fatalf("ordinary items = %d, want 10", n)
	}
}

func TestAudienceBothBatchIsSyntheticOnlyForLabeler_EL10(t *testing.T) {
	svc, pool, _ := env(t, append(synth("price", "one_match", 50), realSeeds("price", 50)...)...)
	id := create(t, svc, req(100, evalv1.Audience_AUDIENCE_BOTH))
	st := store.New(pool)
	lab, err := st.BatchItems(context.Background(), id, store.ViewerLabeler)
	if err != nil {
		t.Fatal(err)
	}
	if len(lab) != 50 {
		t.Fatalf("labeler items = %d, want 50", len(lab))
	}
	for _, it := range lab {
		if !it.Synthetic || it.TraceID[0] != 's' {
			t.Fatalf("labeler view holds a real item: %+v", it)
		}
	}
	adm, err := st.BatchItems(context.Background(), id, store.ViewerAdmin)
	if err != nil {
		t.Fatal(err)
	}
	realN, syn := 0, 0
	for _, it := range adm {
		if it.Synthetic {
			syn++
		} else {
			realN++
		}
	}
	if realN != 50 || syn != 50 {
		t.Fatalf("admin view real %d synthetic %d, want 50 and 50", realN, syn)
	}
}

func TestLabelerQueueNeverHoldsRealTrace_EL04(t *testing.T) {
	svc, pool, _ := env(t, append(synth("price", "one_match", 50), realSeeds("price", 50)...)...)
	r := req(100, evalv1.Audience_AUDIENCE_BOTH)
	id := create(t, svc, r)
	items, err := store.New(pool).BatchItems(context.Background(), id, store.ViewerLabeler)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 50 {
		t.Fatalf("items = %d, want 50", len(items))
	}
	for _, it := range items {
		if !it.Synthetic {
			t.Fatalf("real item in labeler view: %+v", it)
		}
	}
}

func TestRealOnlyBatchEmptyForLabelerView_EL04(t *testing.T) {
	svc, pool, _ := env(t, realSeeds("price", 20)...)
	id := create(t, svc, req(10, evalv1.Audience_AUDIENCE_REAL))
	items, err := store.New(pool).BatchItems(context.Background(), id, store.ViewerLabeler)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("labeler view holds %d items of a real-only batch", len(items))
	}
}

func TestSyntheticOnlyFromTagInStore_EL08(t *testing.T) {
	claimed := seed{id: "claims-synth", feature: "price", scenario: "one_match", synthetic: false}
	svc, pool, _ := env(t, append(realSeeds("price", 4), claimed)...)
	id := create(t, svc, req(5, evalv1.Audience_AUDIENCE_BOTH))
	st := store.New(pool)
	all, err := st.BatchItems(context.Background(), id, store.ViewerAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 5 {
		t.Fatalf("items = %d, want 5", len(all))
	}
	for _, it := range all {
		if it.Synthetic {
			t.Fatalf("item %s stored synthetic without the tag", it.TraceID)
		}
	}
	lab, err := st.BatchItems(context.Background(), id, store.ViewerLabeler)
	if err != nil {
		t.Fatal(err)
	}
	if len(lab) != 0 {
		t.Fatalf("labeler view holds %d untagged items", len(lab))
	}
}

func TestCreateBatchTraceWithoutContextCopiesEmptyContext(t *testing.T) {
	svc, pool, lf := env(t, synth("price", "one_match", 2)...)
	lf.mu.Lock()
	for i := range lf.traces {
		lf.traces[i].Context = ""
	}
	lf.mu.Unlock()
	id := create(t, svc, req(2, evalv1.Audience_AUDIENCE_SYNTHETIC))
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1 AND kind = 'ordinary' AND context = '' AND cards <> 'null'::jsonb`, id); n != 2 {
		t.Fatalf("items with empty context and cards = %d, want 2", n)
	}
}

func usersOf(prefix, user string, n int) []seed {
	out := make([]seed, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, seed{id: fmt.Sprintf("r-%s-%d", prefix, i), feature: "price", user: user})
	}
	return out
}

func eraseOnFirstFetch(lf *fakeLangfuse, pool *pgxpool.Pool, t *testing.T, user string) {
	var once sync.Once
	lf.setOnGet(func(string) { once.Do(func() { tombstone(t, pool, user) }) })
}

func TestCreateBatchSkipsUserErasedAfterDraw(t *testing.T) {
	seeds := append(usersOf("u", "buyer-u", 5), usersOf("o", "buyer-o", 15)...)
	svc, pool, lf := env(t, seeds...)
	eraseOnFirstFetch(lf, pool, t, "buyer-u")
	id := create(t, svc, req(20, evalv1.Audience_AUDIENCE_REAL))
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid AND trace_id LIKE 'r-u-%'`, id); n != 0 {
		t.Fatalf("items of the erased user = %d, want 0", n)
	}
	if r := report(t, svc, id); r.GetSize() != 15 {
		t.Fatalf("size = %d, want 15", r.GetSize())
	}
}

func TestCreateBatchWithoutErasedUsersStoresAll(t *testing.T) {
	seeds := append(usersOf("u", "buyer-u", 5), usersOf("o", "buyer-o", 15)...)
	svc, pool, _ := env(t, seeds...)
	id := create(t, svc, req(20, evalv1.Audience_AUDIENCE_REAL))
	if r := report(t, svc, id); r.GetSize() != 20 {
		t.Fatalf("size = %d, want 20", r.GetSize())
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid`, id); n != 20 {
		t.Fatalf("items = %d, want 20", n)
	}
}

func TestCreateBatchKeepsSyntheticAndGold(t *testing.T) {
	seeds := append(usersOf("u", "buyer-u", 5), synth("price", "one_match", 10)...)
	gold := seed{id: "s-gold", feature: "stock", scenario: "one_match", synthetic: true, user: "buyer-u"}
	seeds = append(seeds, gold)
	svc, pool, lf, locker := envLocked(t, seeds...)
	if _, err := pool.Exec(context.Background(), `UPDATE eval_trace_snapshots SET gold_verdict = 'pass', gold_criterion = 'relevance' WHERE trace_id = 's-gold'`); err != nil {
		t.Fatal(err)
	}
	eraseOnFirstFetch(lf, pool, t, "buyer-u")
	r := req(40, evalv1.Audience_AUDIENCE_BOTH, "price")
	r.GoldRatio = 0.1
	id := create(t, svc, r)
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid AND trace_id LIKE 's-price-%' AND kind = 'ordinary'`, id); n != 10 {
		t.Fatalf("synthetic items = %d, want 10", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid AND trace_id = 's-gold' AND kind = 'gold'`, id); n != 1 {
		t.Fatalf("gold items = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid AND trace_id LIKE 'r-u-%'`, id); n != 0 {
		t.Fatalf("items of the erased user = %d, want 0", n)
	}
	if got := locker.locked(); len(got) != 1 || got[0] != "buyer-u" {
		t.Fatalf("locks = %v, want only buyer-u", got)
	}
}

func TestCreateBatchSkipsDoublesOfErasedUsers(t *testing.T) {
	var seeds []seed
	for _, s := range synth("price", "one_match", 30) {
		s.user = "buyer-u"
		seeds = append(seeds, s)
	}
	svc, pool, lf := env(t, seeds...)
	r := doubleReq(10, evalv1.Audience_AUDIENCE_SYNTHETIC, 0.2)
	first := create(t, svc, r)
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid AND kind = 'double'`, first); n == 0 {
		t.Fatal("control run stored no doubles")
	}
	eraseOnFirstFetch(lf, pool, t, "buyer-u")
	id := create(t, svc, r)
	if n := count(t, pool, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid`, id); n != 0 {
		t.Fatalf("items of the erased user = %d, want 0", n)
	}
}

func TestCreateBatchRequiresAdminBeforeAnyLock(t *testing.T) {
	svc, pool, _, locker := envLocked(t, usersOf("u", "buyer-u", 5)...)
	if _, err := svc.CreateBatch(asLabeler(), req(5, evalv1.Audience_AUDIENCE_REAL)); code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v (%v), want PermissionDenied", code(err), err)
	}
	if got := locker.locked(); len(got) != 0 {
		t.Fatalf("locks = %v, want none", got)
	}
	if got := count(t, pool, `SELECT count(*) FROM eval_batches`); got != 0 {
		t.Fatalf("batch rows = %d, want 0", got)
	}
}
