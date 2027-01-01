package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

func settleRepo(t *testing.T) (*store.PostgresOrderRepository, store.SagaRepository) {
	t.Helper()
	pool := pgPool(t)
	return store.NewPostgresOrderRepository(pool, newOutbox(t, pool)), store.NewPostgresSagaRepository(pool)
}

func mustMove(t *testing.T, repo store.OrderRepository, id string, to store.OrderStatus, from ...store.OrderStatus) store.Order {
	t.Helper()
	code := ""
	switch to {
	case store.OrderStatusShipped:
		code = "TRK-" + id
	case store.OrderStatusCompleted:
		deliver(t, repo, id)
	}
	o, err := repo.UpdateOrderStatusFrom(context.Background(), id, to, from, code)
	if err != nil {
		t.Fatalf("move %s to %v: %v", id, to, err)
	}
	return o
}

func newOrder(t *testing.T, repo store.OrderRepository, method int32, voucher, platform string) store.Order {
	t.Helper()
	o, err := repo.CreateOrder(context.Background(), store.Order{
		BuyerID: "b", SellerID: "s", TotalAmount: 10, PaymentMethod: method,
		VoucherCode: voucher, PlatformVoucherCode: platform, CheckoutID: "chk",
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 10}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func stateOf(t *testing.T, repo store.OrderRepository, id string) int32 {
	t.Helper()
	o, err := repo.GetOrder(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return o.VoucherSettleState
}

var (
	pend  = store.OrderStatusPending
	paid  = store.OrderStatusPaid
	ship  = store.OrderStatusShipped
	canc  = store.OrderStatusCancelled
	compl = store.OrderStatusCompleted
)

func TestVoucherSettleMarkIgnoresOrdersWithoutVoucher_Postgres(t *testing.T) {
	repo, _ := settleRepo(t)

	online := newOrder(t, repo, 2, "", "")
	mustMove(t, repo, online.ID, paid, pend)
	mustMove(t, repo, online.ID, ship, paid)
	mustMove(t, repo, online.ID, compl, ship)
	cod := newOrder(t, repo, store.CodPaymentMethod, "", "")
	mustMove(t, repo, cod.ID, ship, pend)
	mustMove(t, repo, cod.ID, compl, ship)
	cancelled := newOrder(t, repo, 2, "", "")
	mustMove(t, repo, cancelled.ID, canc, pend)

	for _, id := range []string{online.ID, cod.ID, cancelled.ID} {
		if s := stateOf(t, repo, id); s != store.VoucherSettleNone {
			t.Fatalf("order %s without a voucher has state %d, want 0", id, s)
		}
	}
	due, err := repo.ListVoucherUnsettled(context.Background(), store.VoucherSettleCursor{}, 10)
	if err != nil || len(due) != 0 {
		t.Fatalf("unsettled = %d (%v), want none", len(due), err)
	}

	withVoucher := newOrder(t, repo, 2, "V", "")
	if got := mustMove(t, repo, withVoucher.ID, paid, pend); got.VoucherSettleState != store.VoucherSettleCommit {
		t.Fatalf("positive control: paid order with a voucher has state %d, want 1", got.VoucherSettleState)
	}
}

func TestAPaidOrderThatIsCancelledOwesARelease(t *testing.T) {
	repo, _ := settleRepo(t)

	owed := newOrder(t, repo, 2, "V", "P")
	if got := mustMove(t, repo, owed.ID, paid, pend); got.VoucherSettleState != store.VoucherSettleCommit {
		t.Fatalf("paid: state %d, want 1", got.VoucherSettleState)
	}
	if got := mustMove(t, repo, owed.ID, canc, pend, paid); got.VoucherSettleState != store.VoucherSettleRelease {
		t.Fatalf("cancelled with its commit owed: state %d, want 2", got.VoucherSettleState)
	}
	if ok, err := repo.ClearVoucherSettleState(t.Context(), owed.ID, store.VoucherSettleCommit); err != nil || ok {
		t.Fatalf("a sweep with the owed commit cleared the release: %v, %v", ok, err)
	}
	if s := stateOf(t, repo, owed.ID); s != store.VoucherSettleRelease {
		t.Fatalf("state %d, want 2", s)
	}

	done := newOrder(t, repo, 2, "V", "")
	mustMove(t, repo, done.ID, paid, pend)
	if ok, err := repo.ClearVoucherSettleState(t.Context(), done.ID, store.VoucherSettleCommit); err != nil || !ok {
		t.Fatalf("clear the commit: %v, %v", ok, err)
	}
	if got := mustMove(t, repo, done.ID, canc, pend, paid); got.VoucherSettleState != store.VoucherSettleRelease {
		t.Fatalf("cancelled after its commit: state %d, want 2", got.VoucherSettleState)
	}

	unpaid := newOrder(t, repo, 2, "", "P")
	if got := mustMove(t, repo, unpaid.ID, canc, pend); got.VoucherSettleState != store.VoucherSettleRelease {
		t.Fatalf("cancelled unpaid with only a platform voucher: state %d, want 2", got.VoucherSettleState)
	}

	cod := newOrder(t, repo, 0, "V", "")
	mustMove(t, repo, cod.ID, ship, pend)
	if got := mustMove(t, repo, cod.ID, compl, ship); got.VoucherSettleState != store.VoucherSettleCommit {
		t.Fatalf("completed legacy-COD order: state %d, want 1", got.VoucherSettleState)
	}
	onlineDone := newOrder(t, repo, 2, "V", "")
	mustMove(t, repo, onlineDone.ID, paid, pend)
	if _, err := repo.ClearVoucherSettleState(context.Background(), onlineDone.ID, store.VoucherSettleCommit); err != nil {
		t.Fatal(err)
	}
	mustMove(t, repo, onlineDone.ID, ship, paid)
	if got := mustMove(t, repo, onlineDone.ID, compl, ship); got.VoucherSettleState != store.VoucherSettleNone {
		t.Fatalf("completed online order: state %d, want 0", got.VoucherSettleState)
	}
}

func TestVoucherSettleClearIsCompareAndSet_Postgres(t *testing.T) {
	ctx := context.Background()
	repo, _ := settleRepo(t)

	a := newOrder(t, repo, 2, "V", "")
	mustMove(t, repo, a.ID, paid, pend)
	b := newOrder(t, repo, 2, "V", "")
	mustMove(t, repo, b.ID, canc, pend)

	due, err := repo.ListVoucherUnsettled(ctx, store.VoucherSettleCursor{}, 1)
	if err != nil || len(due) != 1 || due[0].ID != a.ID {
		t.Fatalf("first by updated_at = %+v (%v), want the older order", due, err)
	}
	next, err := repo.ListVoucherUnsettled(ctx, store.VoucherSettleCursor{UpdatedAt: due[0].UpdatedAt, ID: due[0].ID}, 1)
	if err != nil || len(next) != 1 || next[0].ID != b.ID {
		t.Fatalf("page after the cursor = %+v (%v), want the newer order", next, err)
	}
	if ok, err := repo.ClearVoucherSettleState(ctx, a.ID, store.VoucherSettleRelease); err != nil || ok {
		t.Fatalf("clear with the wrong expected state: %v %v, want false", ok, err)
	}
	if ok, err := repo.ClearVoucherSettleState(ctx, a.ID, store.VoucherSettleCommit); err != nil || !ok {
		t.Fatalf("clear with the right expected state: %v %v, want true", ok, err)
	}
	if ok, err := repo.ClearVoucherSettleState(ctx, a.ID, store.VoucherSettleCommit); err != nil || ok {
		t.Fatalf("second clear: %v %v, want false", ok, err)
	}
	if due, _ := repo.ListVoucherUnsettled(ctx, store.VoucherSettleCursor{}, 10); len(due) != 1 || due[0].ID != b.ID {
		t.Fatalf("remaining = %+v, want only the cancelled order", due)
	}
}

func seedReservation(t *testing.T, sagas store.SagaRepository, id string, st store.ReservationStatus, expires time.Time) {
	t.Helper()
	ctx := context.Background()
	sg, _, err := sagas.CreateSaga(ctx, store.Saga{BuyerID: "b-" + id})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sagas.CreateReservation(ctx, store.Reservation{
		ID: id, SagaID: sg.ID, SellerID: "s", BuyerID: "b", ListingID: "l", Quantity: 1,
		Status: st, ExpiresAt: expires,
	}); err != nil {
		t.Fatal(err)
	}
}

func releasableIDs(t *testing.T, sagas store.SagaRepository) map[string]bool {
	t.Helper()
	got, err := sagas.FindReleasable(context.Background(), time.Now(), 100)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, r := range got {
		out[r.ID] = true
	}
	return out
}

func TestFindReleasableExcludesUnexpiredPending_Postgres(t *testing.T) {
	_, sagas := settleRepo(t)
	seedReservation(t, sagas, "pending-expired", store.ReservationStatusPending, time.Now().Add(-time.Minute))
	seedReservation(t, sagas, "pending-live", store.ReservationStatusPending, time.Now().Add(time.Hour))

	got := releasableIDs(t, sagas)
	if !got["pending-expired"] {
		t.Fatalf("an expired PENDING reservation must be releasable: %v", got)
	}
	if got["pending-live"] {
		t.Fatalf("an unexpired PENDING reservation must not be releasable: %v", got)
	}
}

func TestFindReleasableExcludesCommitted_Postgres(t *testing.T) {
	_, sagas := settleRepo(t)
	seedReservation(t, sagas, "committed-expired", store.ReservationStatusCommitted, time.Now().Add(-time.Hour))
	seedReservation(t, sagas, "reserved-expired", store.ReservationStatusReserved, time.Now().Add(-time.Hour))

	got := releasableIDs(t, sagas)
	if got["committed-expired"] {
		t.Fatalf("a COMMITTED reservation must never be releasable: %v", got)
	}
	if !got["reserved-expired"] {
		t.Fatalf("positive control: an expired RESERVED reservation is releasable: %v", got)
	}
}
