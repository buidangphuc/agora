package store_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"

	"github.com/buidangphuc/team-eval/internal/store"
)

type recordingLocker struct {
	mu     sync.Mutex
	calls  []string
	erased map[string]bool
	failOn string
	after  func(userHMAC string)
}

func (l *recordingLocker) LockUserForIngest(ctx context.Context, tx pgx.Tx, userHMAC string) (bool, error) {
	l.mu.Lock()
	l.calls = append(l.calls, userHMAC)
	l.mu.Unlock()
	if userHMAC == l.failOn {
		return false, errors.New("lock failed")
	}
	ok, err := store.LockUserForIngest(ctx, tx, userHMAC)
	if err != nil {
		return false, err
	}
	if l.after != nil {
		l.after(userHMAC)
	}
	return ok && !l.erased[userHMAC], nil
}

func batchPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	unsetROPassword(t)
	db := testkit.Postgres(t)
	migrateWith(t, db)
	p, err := pgxpool.New(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func userItems(users ...string) []store.NewItem {
	out := make([]store.NewItem, 0, len(users))
	for i, u := range users {
		out = append(out, store.NewItem{TraceID: "t-" + string(rune('a'+i)), UserHMAC: u, Question: "q", Answer: "a", Context: "c"})
	}
	return out
}

func newBatch() store.NewBatch {
	return store.NewBatch{Size: 5, Criterion: "relevance", Audience: "real", Features: []string{}}
}

func rowCount(t *testing.T, p *pgxpool.Pool, q string, args ...any) int {
	t.Helper()
	var n int
	if err := p.QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestCreateBatchLocksDistinctUsersInSortedOrder(t *testing.T) {
	p := batchPool(t)
	l := &recordingLocker{}
	st := store.New(p, store.WithIngestLocker(l))
	items := userItems("u-c", "u-a", "", "u-c", "u-b", "u-a", "u-c")
	res, err := st.InsertBatch(context.Background(), newBatch(), items)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"u-a", "u-b", "u-c"}; !slices.Equal(l.calls, want) {
		t.Fatalf("lock calls = %v, want %v", l.calls, want)
	}
	if len(res.ErasedUsers) != 0 {
		t.Fatalf("erased users = %v, want none", res.ErasedUsers)
	}
	if n := rowCount(t, p, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid`, res.ID); n != len(items) {
		t.Fatalf("items = %d, want %d", n, len(items))
	}
}

func TestCreateBatchSkipsErasedUsersItems(t *testing.T) {
	p := batchPool(t)
	l := &recordingLocker{erased: map[string]bool{"u-b": true}}
	st := store.New(p, store.WithIngestLocker(l))
	res, err := st.InsertBatch(context.Background(), newBatch(), userItems("u-a", "u-b", "", "u-b"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.ErasedUsers, []string{"u-b"}) {
		t.Fatalf("erased users = %v", res.ErasedUsers)
	}
	if n := rowCount(t, p, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid`, res.ID); n != 2 {
		t.Fatalf("items = %d, want 2", n)
	}
}

func TestCreateBatchLockFailureRollsBack_Postgres(t *testing.T) {
	p := batchPool(t)
	l := &recordingLocker{failOn: "u-b"}
	st := store.New(p, store.WithIngestLocker(l))
	if _, err := st.InsertBatch(context.Background(), newBatch(), userItems("u-a", "u-b", "u-c")); err == nil {
		t.Fatal("want error")
	}
	if n := rowCount(t, p, `SELECT count(*) FROM eval_batches`); n != 0 {
		t.Fatalf("batch rows = %d, want 0", n)
	}
	if n := rowCount(t, p, `SELECT count(*) FROM eval_items`); n != 0 {
		t.Fatalf("item rows = %d, want 0", n)
	}
}

func TestCreateBatchLockOrdersWithErasure_Postgres(t *testing.T) {
	p := batchPool(t)
	ctx := context.Background()
	if _, err := p.Exec(ctx, `INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts) VALUES ('t-a', 'req-a', 'u-a', '{assistant}', 'price', now())`); err != nil {
		t.Fatal(err)
	}
	locked := make(chan struct{})
	release := make(chan struct{})
	l := &recordingLocker{after: func(string) {
		close(locked)
		<-release
	}}
	st := store.New(p, store.WithIngestLocker(l))
	done := make(chan error, 1)
	var batchID string
	go func() {
		res, err := st.InsertBatch(ctx, newBatch(), userItems("u-a"))
		batchID = res.ID
		done <- err
	}()
	select {
	case <-locked:
	case <-time.After(10 * time.Second):
		t.Fatal("insert never took the user's lock")
	}
	erased := make(chan int, 1)
	go func() {
		tx, err := p.Begin(ctx)
		if err != nil {
			erased <- -1
			return
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := store.LockUserForErasure(ctx, tx, "u-a"); err != nil {
			erased <- -1
			return
		}
		if err := store.DeleteTraceData(ctx, tx, []string{"t-a"}); err != nil {
			erased <- -1
			return
		}
		if err := tx.Commit(ctx); err != nil {
			erased <- -1
			return
		}
		erased <- 1
	}()
	select {
	case <-erased:
		t.Fatal("erasure finished while the insert held the user's lock")
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if v := <-erased; v != 1 {
		t.Fatal("erasure failed")
	}
	if n := rowCount(t, p, `SELECT count(*) FROM eval_items WHERE batch_id = $1::uuid`, batchID); n != 0 {
		t.Fatalf("items left after erasure = %d, want 0", n)
	}
}
