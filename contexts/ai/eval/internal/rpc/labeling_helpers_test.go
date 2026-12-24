package rpc_test

import (
	"context"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func lenv(t *testing.T, seeds ...seed) (*rpc.AdminService, *rpc.LabelingService, *pgxpool.Pool, *fakeLangfuse) {
	t.Helper()
	admin, pool, lf := env(t, seeds...)
	return admin, rpc.NewLabelingService(rpc.LabelingDeps{Pool: pool, Langfuse: lf}), pool, lf
}

func asUser(id string, scopes ...string) context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{ID: id, Type: auth.TypeUser, Scopes: scopes})
}

func labelerCtx(id string) context.Context { return asUser(id, "eval.label") }

func adminCtx(id string) context.Context { return asUser(id, "eval.admin", "eval.label") }

func nextTask(ctx context.Context, t *testing.T, svc *rpc.LabelingService) *evalv1.NextTaskResponse {
	t.Helper()
	r, err := svc.NextTask(ctx, &evalv1.NextTaskRequest{})
	if err != nil {
		t.Fatalf("NextTask: %v", err)
	}
	return r
}

func submitPass(ctx context.Context, t *testing.T, svc *rpc.LabelingService, taskID string) {
	t.Helper()
	if _, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{TaskId: taskID, Verdict: evalv1.Verdict_VERDICT_PASS}); err != nil {
		t.Fatalf("SubmitLabel: %v", err)
	}
}

func drain(ctx context.Context, t *testing.T, svc *rpc.LabelingService) []*evalv1.BlindTask {
	t.Helper()
	var out []*evalv1.BlindTask
	for i := 0; i < 5000; i++ {
		r := nextTask(ctx, t, svc)
		if r.Task == nil {
			if r.GetRemaining() != 0 {
				t.Fatalf("no task but remaining %d", r.GetRemaining())
			}
			return out
		}
		out = append(out, r.Task)
		submitPass(ctx, t, svc, r.Task.GetTaskId())
	}
	t.Fatal("queue never drained")
	return nil
}

func taskItem(t *testing.T, pool *pgxpool.Pool, taskID string) (trace string, synthetic bool, batch string) {
	t.Helper()
	err := pool.QueryRow(context.Background(), `
SELECT i.trace_id, i.synthetic, t.batch_id::text FROM eval_tasks t JOIN eval_items i ON i.item_id = t.item_id
WHERE t.task_id = $1::uuid`, taskID).Scan(&trace, &synthetic, &batch)
	if err != nil {
		t.Fatalf("task %s lookup: %v", taskID, err)
	}
	return
}

func traceIDs(t *testing.T, pool *pgxpool.Pool, tasks []*evalv1.BlindTask) []string {
	t.Helper()
	out := make([]string, 0, len(tasks))
	for _, k := range tasks {
		tr, _, _ := taskItem(t, pool, k.GetTaskId())
		out = append(out, tr)
	}
	return out
}

func bulkBatch(t *testing.T, pool *pgxpool.Pool, n int) string {
	t.Helper()
	ctx := context.Background()
	var id string
	err := pool.QueryRow(ctx, `
INSERT INTO eval_batches (size, criterion, audience, features) VALUES ($1, 'relevance', 'synthetic', '{price}') RETURNING batch_id::text`, n).Scan(&id)
	if err != nil {
		t.Fatalf("bulk batch: %v", err)
	}
	_, err = pool.Exec(ctx, `
INSERT INTO eval_items (batch_id, trace_id, kind, synthetic, question, answer, cards, context)
SELECT $1::uuid, 'bulk-' || g, 'ordinary', true, 'q ' || g, 'a ' || g, '[]'::jsonb, 'c ' || g FROM generate_series(1, $2) g`, id, n)
	if err != nil {
		t.Fatalf("bulk items: %v", err)
	}
	return id
}

func checkP95(t *testing.T, ds []time.Duration, limit time.Duration) {
	t.Helper()
	got := p95(ds)
	t.Logf("p95 = %v, limit %v, race detector %t", got, limit, raceEnabled)
	if got > limit && !raceEnabled {
		t.Fatal("p95 is over the limit")
	}
}

func p95(ds []time.Duration) time.Duration {
	sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
	return ds[(len(ds)*95+99)/100-1]
}

func concurrently(n int, f func(i int) time.Duration) []time.Duration {
	out := make([]time.Duration, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = f(i)
		}()
	}
	wg.Wait()
	return out
}
