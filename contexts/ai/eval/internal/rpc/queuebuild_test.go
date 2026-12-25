package rpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func TestNoQueueForABatchDeletedMeanwhile(t *testing.T) {
	ctx := context.Background()
	_, svc, pool, _ := lenv(t)
	batch := bulkBatch(t, pool, 5)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM eval_batches WHERE batch_id = $1::uuid`, batch); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		task *evalv1.BlindTask
		err  error
	}
	got := make(chan answer, 1)
	go func() {
		r, err := svc.NextTask(labelerCtx("lab-a"), &evalv1.NextTaskRequest{})
		got <- answer{r.GetTask(), err}
	}()
	waitForLock(t, pool)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if a := <-got; a.err != nil || a.task != nil {
		t.Fatalf("task = %v, err = %v, want neither", a.task, a.err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_tasks`); n != 0 {
		t.Fatalf("%d tasks for a deleted batch", n)
	}
}

func waitForLock(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if count(t, pool, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no session waits for the deleted batch")
}
