package store_test

import (
	"context"
	"fmt"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func announcedStock(t *testing.T, pool *pgxpool.Pool, listing string) map[string]int32 {
	t.Helper()
	rows, err := pool.Query(t.Context(), `SELECT payload FROM outbox_events WHERE aggregate_id = $1`, listing)
	if err != nil {
		t.Fatalf("query outbox: %v", err)
	}
	defer rows.Close()
	stock, newest := map[string]int32{}, map[string]time.Time{}
	take := func(id string, at time.Time, value int32) {
		if at.After(newest[id]) {
			stock[id], newest[id] = value, at
		}
	}
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatalf("scan outbox: %v", err)
		}
		var env eventsv1.EventEnvelope
		var ev listingv1.ListingStockChanged
		if err := proto.Unmarshal(raw, &env); err != nil {
			t.Fatalf("envelope: %v", err)
		}
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatalf("payload: %v", err)
		}
		at := env.GetOccurredAt().AsTime()
		take("", at, ev.GetStock())
		for _, v := range ev.GetVariants() {
			take(v.GetId(), at, v.GetStock())
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read outbox: %v", err)
	}
	return stock
}

func wantAnnouncedStockIsStored(t *testing.T, repo *store.PostgresListingRepository, pool *pgxpool.Pool, listing string) {
	t.Helper()
	l, err := repo.Get(t.Context(), listing)
	if err != nil {
		t.Fatalf("get %s: %v", listing, err)
	}
	announced := announcedStock(t, pool, listing)
	stored := map[string]int32{"": l.Stock}
	for _, v := range l.Variants {
		if _, ok := announced[v.ID]; ok {
			stored[v.ID] = v.Stock
		}
	}
	if !maps.Equal(announced, stored) {
		t.Fatalf("stock by newest occurred_at = %v, want the stored stock %v (\"\" is the base stock)", announced, stored)
	}
}

func lockWaiters(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var waiting int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock' AND pid <> pg_backend_pid()`).Scan(&waiting); err != nil {
		t.Fatalf("read lock waiters: %v", err)
	}
	return waiting
}

func whileBaseReserveIsUncommitted(t *testing.T, pool *pgxpool.Pool, other func() error) {
	t.Helper()
	build := rpc.NewStockEventBuilder()
	announced, commit := make(chan struct{}), make(chan struct{})
	held := store.NewPostgresListingRepository(pool).WithStockEvents(newOutboxStore(t, pool),
		func(ctx context.Context, snap store.StockSnapshot) (store.OutboxRow, error) {
			row, err := build(ctx, snap)
			close(announced)
			<-commit
			return row, err
		})
	reserved := make(chan error, 1)
	go func() { reserved <- held.ReserveStockIdempotent(t.Context(), "r-held", "L1", "", 2, farFuture) }()
	select {
	case <-announced:
	case err := <-reserved:
		t.Fatalf("base reserve ended before its event: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- other() }()
	finished := false
	var otherErr error
	testkit.Eventually(t, 20*time.Second, func() bool {
		select {
		case otherErr = <-done:
			finished = true
			return true
		default:
		}
		return lockWaiters(t, pool) > 0
	})
	close(commit)
	if err := <-reserved; err != nil {
		t.Fatalf("base reserve: %v", err)
	}
	if !finished {
		otherErr = <-done
	}
	if otherErr != nil {
		t.Fatalf("concurrent operation: %v", otherErr)
	}
}

func realStockEventRepo(t *testing.T) (*store.PostgresListingRepository, *pgxpool.Pool) {
	t.Helper()
	repo, pool := newPGRepo(t.Context(), t)
	return repo.WithStockEvents(newOutboxStore(t, pool), rpc.NewStockEventBuilder()), pool
}

func TestPG_StockEvents_VariantReserveDuringABaseReserveAnnouncesTheCommittedBaseStock(t *testing.T) {
	repo, pool := realStockEventRepo(t)
	seedStocked(t, repo, "L1", 10, store.Variant{ID: "V1", Name: "one", Stock: 6})
	whileBaseReserveIsUncommitted(t, pool, func() error {
		return repo.ReserveStockIdempotent(t.Context(), "r-variant", "L1", "V1", 1, farFuture)
	})
	wantAnnouncedStockIsStored(t, repo, pool, "L1")
}

func TestPG_StockEvents_VariantReturnDuringABaseReserveAnnouncesTheCommittedBaseStock(t *testing.T) {
	for name, giveBack := range map[string]func(context.Context, *store.PostgresListingRepository) error{
		"release": func(ctx context.Context, repo *store.PostgresListingRepository) error {
			_, err := repo.ReleaseReservation(ctx, "r-variant")
			return err
		},
		"sweep": func(ctx context.Context, repo *store.PostgresListingRepository) error {
			_, err := repo.SweepExpiredReservations(ctx, time.Now())
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			repo, pool := realStockEventRepo(t)
			seedStocked(t, repo, "L1", 10, store.Variant{ID: "V1", Name: "one", Stock: 6})
			if err := repo.ReserveStockIdempotent(t.Context(), "r-variant", "L1", "V1", 1, time.Now().Add(-time.Minute)); err != nil {
				t.Fatalf("reserve variant: %v", err)
			}
			whileBaseReserveIsUncommitted(t, pool, func() error { return giveBack(t.Context(), repo) })
			wantAnnouncedStockIsStored(t, repo, pool, "L1")
		})
	}
}

func TestPG_SweepLocksListingsInIDOrderSoASellerHoldCannotDeadlockWithIt(t *testing.T) {
	repo, pool := realStockEventRepo(t)
	ctx := t.Context()
	for _, listing := range []string{"L2", "L1"} {
		seedStocked(t, repo, listing, 10)
		if err := repo.ReserveStockIdempotent(ctx, "r-"+listing, listing, "", 1, time.Now().Add(-time.Minute)); err != nil {
			t.Fatalf("reserve %s: %v", listing, err)
		}
	}
	hold, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = hold.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := hold.Exec(ctx, `SELECT 1 FROM listings WHERE id = 'L1' FOR UPDATE`); err != nil {
		t.Fatalf("lock L1: %v", err)
	}
	swept := make(chan error, 1)
	go func() {
		_, err := repo.SweepExpiredReservations(ctx, time.Now())
		swept <- err
	}()
	testkit.Eventually(t, 20*time.Second, func() bool { return lockWaiters(t, pool) > 0 })
	if _, err := hold.Exec(ctx, `SELECT 1 FROM listings WHERE id = 'L2' FOR UPDATE NOWAIT`); err != nil {
		t.Errorf("lock L2 while the sweep waits for L1: %v, want it free", err)
	}
	if err := hold.Rollback(ctx); err != nil {
		t.Fatalf("end the hold: %v", err)
	}
	if err := <-swept; err != nil {
		t.Fatalf("sweep: %v", err)
	}
	for _, listing := range []string{"L1", "L2"} {
		wantAnnouncedStockIsStored(t, repo, pool, listing)
	}
}

func TestPG_StockEvents_NewestEventOfParallelReservesAndBaseReleasesHoldsTheStoredStock(t *testing.T) {
	repo, pool := realStockEventRepo(t)
	ctx := t.Context()
	for round := range 60 {
		listing := fmt.Sprintf("L-%d", round)
		variants := []string{"", listing + "-a", listing + "-b"}
		seedStocked(t, repo, listing, 50, store.Variant{ID: variants[1], Name: "a", Stock: 50}, store.Variant{ID: variants[2], Name: "b", Stock: 50})
		start := make(chan struct{})
		errs := make([]error, 12)
		var wg sync.WaitGroup
		for i := range errs {
			id := fmt.Sprintf("%s-r%d", listing, i)
			run := func() error {
				return repo.ReserveStockIdempotent(ctx, id, listing, variants[i%3], int32(i%4+1), farFuture)
			}
			if i%6 == 3 {
				if err := repo.ReserveStockIdempotent(ctx, id, listing, "", 3, farFuture); err != nil {
					t.Fatalf("reserve %s: %v", id, err)
				}
				run = func() error {
					_, err := repo.ReleaseReservation(ctx, id)
					return err
				}
			}
			wg.Go(func() {
				<-start
				errs[i] = run()
			})
		}
		close(start)
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("round %d: operation %d: %v", round, i, err)
			}
		}
		wantAnnouncedStockIsStored(t, repo, pool, listing)
	}
}
