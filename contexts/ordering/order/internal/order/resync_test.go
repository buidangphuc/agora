package order_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
)

// Orders placed before the upgrade: the order service has COMMITTED reservations whose
// team-domain twins are still active (one was already swept).
func preUpgradeState(t *testing.T, n int) (*fake.InMemorySagaRepository, *upstreamtest.Domain, []string) {
	t.Helper()
	ctx := context.Background()
	sagas := fake.NewInMemorySagaRepository()
	domain := upstreamtest.NewDomain(map[string]int32{"lst_1": 1000})
	var ids []string
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("res-%03d", i)
		r := store.Reservation{
			ID: id, SagaID: "s", OrderID: fmt.Sprintf("ord-%d", i), ListingID: "lst_1", Quantity: 1,
			Status: store.ReservationStatusCommitted, ExpiresAt: time.Now(),
		}
		if _, err := sagas.CreateReservation(ctx, r); err != nil {
			t.Fatal(err)
		}
		if _, err := domain.ReserveStock(ctx, reserveReq(r)); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	// A RELEASED local row is not re-synced.
	_, _ = sagas.CreateReservation(ctx, store.Reservation{
		ID: "res-released", SagaID: "s", ListingID: "lst_1", Quantity: 1,
		Status: store.ReservationStatusReleased, ExpiresAt: time.Now(),
	})
	return sagas, domain, ids
}

func TestResyncCommittedReservations_IdempotentSecondRunChangesNothing(t *testing.T) {
	ctx := context.Background()
	sagas, domain, ids := preUpgradeState(t, 450) // > one page
	// One of them was already swept by team-domain before the resync ran.
	if _, err := domain.ReleaseStock(ctx, releaseReq(ids[7])); err != nil {
		t.Fatalf("release: %v", err)
	}
	stockBefore := domain.Stock("lst_1")

	rep, err := order.ResyncCommittedReservations(ctx, sagas, domain, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Scanned != 450 || rep.Committed != 449 || rep.Released != 1 || rep.Failed != 0 || !rep.NeedsAttention() {
		t.Fatalf("first run: %+v", rep)
	}
	for i, id := range ids {
		want := upstreamtest.StateCommitted
		if i == 7 {
			want = upstreamtest.StateReleased
		}
		if got := domain.State(id); got != want {
			t.Fatalf("%s: %q want %q", id, got, want)
		}
	}
	if domain.Sweep() != 0 || domain.Stock("lst_1") != stockBefore {
		t.Fatal("after the resync team-domain's sweep must restore nothing")
	}

	rep2, err := order.ResyncCommittedReservations(ctx, sagas, domain, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep2 != rep {
		t.Fatalf("second run must see the same picture: %+v vs %+v", rep2, rep)
	}
	if domain.Stock("lst_1") != stockBefore {
		t.Fatal("the second run must change nothing")
	}
	local, _ := sagas.ListCommittedReservations(ctx, "", 1000)
	if len(local) != 450 {
		t.Fatalf("the resync must not write locally: %d committed rows", len(local))
	}
}

func TestResyncCommittedReservations_DryRunAndOldDomain(t *testing.T) {
	ctx := context.Background()
	sagas, domain, _ := preUpgradeState(t, 3)
	rep, err := order.ResyncCommittedReservations(ctx, sagas, domain, nil, true)
	if err != nil || rep.Scanned != 3 || domain.Calls.Commit != 0 {
		t.Fatalf("dry run: %+v %v commits=%d", rep, err, domain.Calls.Commit)
	}
	domain.CommitErr = func(string) error { return status.Error(codes.Unimplemented, "old") }
	if _, err := order.ResyncCommittedReservations(ctx, sagas, domain, nil, false); !errors.Is(err, order.ErrDomainNotUpgraded) {
		t.Fatalf("want ErrDomainNotUpgraded, got %v", err)
	}
}

func TestResyncDryRunCountsAndCallsNothing(t *testing.T) {
	ctx := context.Background()
	sagas, domain, _ := preUpgradeState(t, 4)
	rep, err := order.ResyncCommittedReservations(ctx, sagas, domain, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Scanned != 4 || rep.Committed != 0 {
		t.Fatalf("A dry run counts rows and calls nothing: %+v", rep)
	}
	if domain.Calls.Commit != 0 || domain.Calls.Release != 0 {
		t.Fatalf("A dry run must make no commit or release call: %+v", domain.Calls)
	}
}

func TestResyncReportsNotFoundNeedsAttention(t *testing.T) {
	ctx := context.Background()
	sagas, domain, ids := preUpgradeState(t, 3)
	domain.CommitErr = func(id string) error {
		if id == ids[1] {
			return status.Error(codes.NotFound, "unknown reservation")
		}
		return nil
	}
	rep, err := order.ResyncCommittedReservations(ctx, sagas, domain, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.NotFound != 1 || !rep.NeedsAttention() || rep.Scanned != 3 {
		t.Fatalf("A row released in team-domain needs attention: %+v", rep)
	}
}

type failingCommittedList struct{ store.SagaRepository }

func (failingCommittedList) ListCommittedReservations(context.Context, string, int) ([]store.Reservation, error) {
	return nil, errors.New("connection refused")
}

func TestResyncFailsWhenPostgresUnreachable(t *testing.T) {
	domain := upstreamtest.NewDomain(map[string]int32{"lst_1": 10})
	_, err := order.ResyncCommittedReservations(context.Background(), failingCommittedList{fake.NewInMemorySagaRepository()}, domain, nil, false)
	if err == nil {
		t.Fatal("An unreachable Postgres exits 1 without calling team-domain: want an error")
	}
	if c := domain.Calls; c.Reserve != 0 || c.Commit != 0 || c.Release != 0 {
		t.Fatalf("An unreachable Postgres exits 1 without calling team-domain: calls %+v", c)
	}
}
