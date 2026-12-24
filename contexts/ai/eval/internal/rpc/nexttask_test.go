package rpc_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func TestTwoLabelersSeeDifferentOrders_EB07(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(20, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	a := traceIDs(t, pool, drain(labelerCtx("lab-a"), t, svc))
	b := traceIDs(t, pool, drain(labelerCtx("lab-b"), t, svc))
	if len(a) != 20 || len(b) != 20 {
		t.Fatalf("served %d and %d tasks, want 20 each", len(a), len(b))
	}
	if slices.Equal(a, b) {
		t.Fatalf("both labelers saw the identical order %v", a)
	}
}

func TestNextTaskStableUntilAnswered_EB08(t *testing.T) {
	admin, svc, _, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	first := nextTask(ctx, t, svc)
	second := nextTask(ctx, t, svc)
	if first.Task == nil || first.Task.GetTaskId() == "" {
		t.Fatal("first NextTask carried no task")
	}
	if first.Task.GetTaskId() != second.GetTask().GetTaskId() {
		t.Fatalf("task ids differ: %q vs %q", first.Task.GetTaskId(), second.GetTask().GetTaskId())
	}
}

func TestParallelNextTaskCallsBuildOneQueue(t *testing.T) {
	const calls = 20
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")

	served, errs := make([]string, calls), make([]error, calls)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range calls {
		wg.Go(func() {
			<-start
			r, err := svc.NextTask(ctx, &evalv1.NextTaskRequest{})
			served[i], errs[i] = r.GetTask().GetTaskId(), err
		})
	}
	close(start)
	wg.Wait()

	for i := range calls {
		if errs[i] != nil {
			t.Fatalf("call %d: %v", i, errs[i])
		}
	}
	if served[0] == "" || len(slices.Compact(slices.Clone(served))) != 1 {
		t.Errorf("parallel calls served the tasks %v, want one", served)
	}
	var rows, positions int
	if err := pool.QueryRow(ctx, `SELECT count(*), count(DISTINCT position) FROM eval_tasks`).Scan(&rows, &positions); err != nil {
		t.Fatal(err)
	}
	if rows != 8 || positions != 8 {
		t.Errorf("queue holds %d tasks at %d positions, want 8 at 8", rows, positions)
	}
}

func TestExhaustedQueueReturnsNoTask_EB09(t *testing.T) {
	admin, svc, _, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	if n := len(drain(ctx, t, svc)); n != 8 {
		t.Fatalf("drained %d, want 8", n)
	}
	r := nextTask(ctx, t, svc)
	if r.Task != nil || r.GetRemaining() != 0 {
		t.Fatalf("exhausted queue returned task=%v remaining=%d", r.Task, r.GetRemaining())
	}
}

func TestRemainingCountsDown_EB18(t *testing.T) {
	admin, svc, _, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(20, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	first := nextTask(ctx, t, svc)
	if first.GetRemaining() != 20 {
		t.Fatalf("first remaining = %d, want 20", first.GetRemaining())
	}
	submitPass(ctx, t, svc, first.Task.GetTaskId())
	second := nextTask(ctx, t, svc)
	if second.GetRemaining() != 19 {
		t.Fatalf("second remaining = %d, want 19", second.GetRemaining())
	}
}

func TestNextTaskRequiresLabelScope_EB10(t *testing.T) {
	admin, svc, _, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	for name, ctx := range map[string]context.Context{
		"buyer":      asBuyer(),
		"admin only": asUser("adm", "eval.admin"),
	} {
		r, err := svc.NextTask(ctx, &evalv1.NextTaskRequest{})
		if code(err) != codes.PermissionDenied {
			t.Fatalf("%s: code = %v, want PermissionDenied", name, code(err))
		}
		if r != nil && r.Task != nil {
			t.Fatalf("%s: denied call returned a task", name)
		}
	}
}

func TestOldestBatchDrainsFirst_EB25(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	a := create(t, admin, req(10, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	b := create(t, admin, req(6, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	for i := 0; i < 10; i++ {
		r := nextTask(ctx, t, svc)
		if r.Task == nil {
			t.Fatalf("call %d: no task", i+1)
		}
		if _, _, batch := taskItem(t, pool, r.Task.GetTaskId()); batch != a {
			t.Fatalf("call %d served batch %s, want A %s", i+1, batch, a)
		}
		if want := int32(10 - i); r.GetRemaining() != want {
			t.Fatalf("call %d remaining = %d, want %d", i+1, r.GetRemaining(), want)
		}
		submitPass(ctx, t, svc, r.Task.GetTaskId())
	}
	r := nextTask(ctx, t, svc)
	if r.Task == nil {
		t.Fatal("11th call: no task")
	}
	if _, _, batch := taskItem(t, pool, r.Task.GetTaskId()); batch != b {
		t.Fatalf("11th call served batch %s, want B %s", batch, b)
	}
	if r.GetRemaining() != 6 {
		t.Fatalf("11th remaining = %d, want 6", r.GetRemaining())
	}
	submitPass(ctx, t, svc, r.Task.GetTaskId())
	for i := 0; i < 5; i++ {
		x := nextTask(ctx, t, svc)
		submitPass(ctx, t, svc, x.Task.GetTaskId())
	}
	end := nextTask(ctx, t, svc)
	if end.Task != nil || end.GetRemaining() != 0 {
		t.Fatalf("after 16 submits: task=%v remaining=%d", end.Task, end.GetRemaining())
	}
}

func TestEmptyUserIDNotFound_EB26(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := auth.WithPrincipal(context.Background(), auth.Principal{ID: "", Type: auth.TypeUser, Scopes: []string{"eval.label"}})
	_, err := svc.NextTask(ctx, &evalv1.NextTaskRequest{})
	if code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound (err=%v)", code(err), err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_tasks`); n != 0 {
		t.Fatalf("%d tasks built for an empty user id", n)
	}
}

func TestUnauthenticatedNextTaskDenied_EL09(t *testing.T) {
	admin, svc, _, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	r, err := svc.NextTask(context.Background(), &evalv1.NextTaskRequest{})
	if code(err) != codes.Unauthenticated {
		t.Fatalf("code = %v, want Unauthenticated", code(err))
	}
	if r != nil && (r.Task != nil || r.GetRemaining() != 0) {
		t.Fatalf("denied call returned fields: %v", r)
	}
}

func populated(m protoreflect.Message) int {
	n := 0
	m.Range(func(protoreflect.FieldDescriptor, protoreflect.Value) bool { n++; return true })
	return n
}

func TestResponseCarriesOnlyBlindFields_EL01(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 2)...)
	create(t, admin, req(4, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := context.Background()
	for _, q := range []string{
		`UPDATE eval_items SET question = 'Gia bao nhieu', answer = 'Khoang mot tram nghin', context = 'Thong tin them'`,
		`INSERT INTO eval_judge_scores (trace_id, judge, criterion, verdict, critique)
		 SELECT trace_id, 'relevance', 'relevance', 'fail', 'model-zz9 said no' FROM eval_items`,
		`UPDATE eval_trace_snapshots SET arm = 'B', tags = tags || ARRAY['guard_fail', 'arm:B']`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	r := nextTask(labelerCtx("lab-a"), t, svc)
	if r.Task == nil {
		t.Fatal("no task")
	}
	if n := r.ProtoReflect().Descriptor().Fields().Len(); n != 2 {
		t.Fatalf("NextTaskResponse declares %d fields, want 2", n)
	}
	if n := r.Task.ProtoReflect().Descriptor().Fields().Len(); n != 5 {
		t.Fatalf("BlindTask declares %d fields, want 5", n)
	}
	if populated(r.ProtoReflect()) != 2 {
		t.Fatalf("response populates %d fields, want 2", populated(r.ProtoReflect()))
	}
	if populated(r.Task.ProtoReflect()) != 5 {
		t.Fatalf("task populates %d fields, want 5: %v", populated(r.Task.ProtoReflect()), r.Task)
	}
	if len(r.Task.GetCards()) == 0 {
		t.Fatal("task has no cards")
	}
	for _, c := range r.Task.GetCards() {
		if populated(c.ProtoReflect()) != 4 || c.ProtoReflect().Descriptor().Fields().Len() != 4 {
			t.Fatalf("card is not exactly title/price/currency/image_url: %v", c)
		}
	}
	trace, _, _ := taskItem(t, pool, r.Task.GetTaskId())
	raw, err := proto.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"guard_fail", "arm:B", "model-zz9", trace} {
		if strings.Contains(string(raw), leak) {
			t.Fatalf("serialized response leaks %q", leak)
		}
	}
}

func TestControlsLookLikeOrdinaryTasks_EL02(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	id := create(t, admin, &evalv1.CreateBatchRequest{
		Size: 20, Criterion: "relevance", Audience: evalv1.Audience_AUDIENCE_SYNTHETIC, Features: []string{"price"},
		GoldRatio: 0.1, RepeatRatio: 0.2, DoubleRatio: 0.2,
	})
	if _, err := pool.Exec(context.Background(), `
INSERT INTO eval_items (batch_id, trace_id, kind, synthetic, question, answer, cards, context, expected_verdict)
SELECT $1::uuid, 'gold-' || g, 'gold', true, 'gold q ' || g, 'gold a ' || g, '[{"title":"A","price":1,"currency":"VND","image_url":"u"}]'::jsonb, 'ctx', 'pass'
FROM generate_series(1, 4) g`, id); err != nil {
		t.Fatalf("seed gold: %v", err)
	}
	tasks := drain(labelerCtx("lab-a"), t, svc)
	kinds := map[string]int{}
	rows, err := pool.Query(context.Background(), `SELECT kind, count(*) FROM eval_tasks WHERE batch_id = $1::uuid GROUP BY kind`, id)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		var n int
		if err := rows.Scan(&k, &n); err != nil {
			t.Fatal(err)
		}
		kinds[k] = n
	}
	rows.Close()
	if kinds["repeat"] == 0 || kinds["ordinary"] == 0 {
		t.Fatalf("queue lacks control mix, kinds = %v", kinds)
	}
	if len(tasks) < 22 {
		t.Fatalf("served %d tasks, want at least 22", len(tasks))
	}
	ids := make([]string, 0, len(tasks))
	seen := map[string]bool{}
	for _, k := range tasks {
		if _, err := uuid.Parse(k.GetTaskId()); err != nil {
			t.Fatalf("task id %q is not a UUID", k.GetTaskId())
		}
		if seen[k.GetTaskId()] {
			t.Fatalf("task id %q served twice", k.GetTaskId())
		}
		seen[k.GetTaskId()] = true
		ids = append(ids, k.GetTaskId())
		if populated(k.ProtoReflect()) != 5 {
			t.Fatalf("task %v populates %d fields, want 5", k, populated(k.ProtoReflect()))
		}
	}
	lcp := ids[0]
	for _, x := range ids[1:] {
		for !strings.HasPrefix(x, lcp) {
			lcp = lcp[:len(lcp)-1]
		}
	}
	if len(lcp) > 2 {
		t.Fatalf("task ids share prefix %q", lcp)
	}
}

func TestErrorMessageLeaksNothing_EL03(t *testing.T) {
	admin, svc, _, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	nextTask(ctx, t, svc)
	_, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{TaskId: uuid.NewString(), Verdict: evalv1.Verdict_VERDICT_PASS})
	if code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", code(err))
	}
	if msg := status.Convert(err).Message(); msg != "task not found" {
		t.Fatalf("message = %q, want %q", msg, "task not found")
	}
	_, err = svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{TaskId: "not-a-uuid", Verdict: evalv1.Verdict_VERDICT_PASS})
	if code(err) != codes.NotFound || status.Convert(err).Message() != "task not found" {
		t.Fatalf("malformed id: code=%v msg=%q, want NotFound \"task not found\"", code(err), status.Convert(err).Message())
	}
}

func bothPool() []seed {
	return append(synth("price", "one_match", 50), realSeeds("price", 50)...)
}

func TestLabelerQueueNeverHoldsRealTrace_EL04_NextTask(t *testing.T) {
	admin, svc, pool, _ := lenv(t, bothPool()...)
	create(t, admin, req(100, evalv1.Audience_AUDIENCE_BOTH, "price"))
	tasks := drain(labelerCtx("lab-a"), t, svc)
	if len(tasks) != 50 {
		t.Fatalf("served %d tasks, want 50", len(tasks))
	}
	for _, k := range tasks {
		if tr, syn, _ := taskItem(t, pool, k.GetTaskId()); !syn {
			t.Fatalf("labeler served real trace %s", tr)
		}
	}
}

func TestRealTaskIDNotFoundForLabeler_EL05(t *testing.T) {
	admin, svc, pool, _ := lenv(t, bothPool()...)
	create(t, admin, req(100, evalv1.Audience_AUDIENCE_BOTH, "price"))
	nextTask(adminCtx("adm-1"), t, svc)
	var realTask string
	err := pool.QueryRow(context.Background(), `
SELECT t.task_id::text FROM eval_tasks t JOIN eval_items i ON i.item_id = t.item_id
WHERE t.labeler_id = 'adm-1' AND NOT i.synthetic LIMIT 1`).Scan(&realTask)
	if err != nil {
		t.Fatalf("no real task in admin queue: %v", err)
	}
	_, err = svc.SubmitLabel(labelerCtx("lab-a"), &evalv1.SubmitLabelRequest{TaskId: realTask, Verdict: evalv1.Verdict_VERDICT_PASS})
	if code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", code(err))
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 0 {
		t.Fatalf("%d labels stored", n)
	}
}

func TestRealOnlyBatchEmptyForLabeler_EL06(t *testing.T) {
	admin, svc, _, _ := lenv(t, realSeeds("price", 10)...)
	create(t, admin, req(5, evalv1.Audience_AUDIENCE_REAL, "price"))
	r := nextTask(labelerCtx("lab-a"), t, svc)
	if r.Task != nil || r.GetRemaining() != 0 {
		t.Fatalf("labeler got task=%v remaining=%d on a real-only batch", r.Task, r.GetRemaining())
	}
}

func TestAdminDrainsRealAndSynthetic_EL07(t *testing.T) {
	admin, svc, pool, _ := lenv(t, bothPool()...)
	create(t, admin, req(100, evalv1.Audience_AUDIENCE_BOTH, "price"))
	tasks := drain(adminCtx("adm-1"), t, svc)
	var realN, synN int
	for _, k := range tasks {
		if _, syn, _ := taskItem(t, pool, k.GetTaskId()); syn {
			synN++
		} else {
			realN++
		}
	}
	if realN != 50 || synN != 50 {
		t.Fatalf("admin served real=%d synthetic=%d, want 50 and 50", realN, synN)
	}
}
