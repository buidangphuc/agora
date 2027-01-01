package store_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	ordersvc "github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type backRig struct {
	*undoRig
	domain *upstreamtest.Domain
	svc    *ordersvc.OrderService
}

func newBackRig(t *testing.T) *backRig {
	t.Helper()
	r := &backRig{undoRig: newUndoRig(t), domain: upstreamtest.NewDomain(map[string]int32{"shirts": 10, "bundled": 10})}
	svc, err := ordersvc.NewOrderService(r.orders, nil, r.returns, r.domain,
		struct {
			identityv1.AddressServiceClient
		}{}, slog.New(slog.DiscardHandler),
		ordersvc.WithSagaRepository(store.NewPostgresSagaRepository(r.pool)),
		ordersvc.WithPromotionClient(struct{ ordersvc.PromotionClient }{}),
		ordersvc.WithOrderFlashSaleClient(struct{ ordersvc.OrderFlashClient }{}),
		ordersvc.WithXuClient(struct{ ordersvc.XuClient }{}),
		ordersvc.WithOrderShipper(r.orders))
	if err != nil {
		t.Fatal(err)
	}
	r.svc = svc
	return r
}

func (r *backRig) sold() store.Order {
	r.t.Helper()
	o := r.delivered(workedLines, func(in *store.Order) {
		for i := range in.Items {
			in.Items[i].ReservationID = uid("res")
			sellUnits(r.t, r.domain, in.Items[i])
		}
	})
	return o
}

func sellUnits(t *testing.T, domain *upstreamtest.Domain, item store.OrderItem) {
	t.Helper()
	ctx := t.Context()
	if _, err := domain.ReserveStock(ctx, &listingv1.ReserveStockRequest{ListingId: item.ListingID, Quantity: item.Quantity, ReservationId: item.ReservationID}); err != nil {
		t.Fatal(err)
	}
	if _, err := domain.CommitReservation(ctx, &listingv1.CommitReservationRequest{ReservationId: item.ReservationID}); err != nil {
		t.Fatal(err)
	}
}

func (r *backRig) returned(o store.Order) store.Undo {
	r.t.Helper()
	return r.settle(r.ask(goodsClaim(o, uid("k"), unitsOf(o, 0, 2), unitsOf(o, 1, 1))).ID)
}

func (r *backRig) say(o store.Order, returnID string, first, second int32) (orderv1.UndoStockState, error) {
	return r.svc.RecordGoodsBack(context.Background(), o.SellerID, returnID,
		[]store.ClaimLine{unitsOf(o, 0, first), unitsOf(o, 1, second)})
}

func (r *backRig) wantState(returnID string, want orderv1.UndoStockState) {
	r.t.Helper()
	ret, err := r.returns.GetReturn(r.t.Context(), returnID)
	if err != nil {
		r.t.Fatal(err)
	}
	if ret.Undo == nil || ret.Undo.StockState != want {
		r.t.Fatalf("undo = %+v, want stock state %v", ret.Undo, want)
	}
}

func (r *backRig) wantStock(shirts, bundled int32) {
	r.t.Helper()
	if got, other := r.domain.Stock("shirts"), r.domain.Stock("bundled"); got != shirts || other != bundled {
		r.t.Fatalf("stock = %d and %d, want %d and %d", got, other, shirts, bundled)
	}
}

func TestOneOfTwoCanBeSoldAgain(t *testing.T) {
	r := newBackRig(t)
	o := r.sold()
	u := r.returned(o)
	r.wantState(u.ReturnID, orderv1.UndoStockState_UNDO_STOCK_STATE_WAITING_SELLER)
	r.wantStock(7, 9)
	for range 2 {
		state, err := r.say(o, u.ReturnID, 1, 0)
		if err != nil || state != orderv1.UndoStockState_UNDO_STOCK_STATE_RETURNED {
			t.Fatalf("say = %v, %v", state, err)
		}
	}
	r.wantStock(8, 9)
	r.wantState(u.ReturnID, orderv1.UndoStockState_UNDO_STOCK_STATE_RETURNED)
	if r.domain.Calls.Return != 1 || r.domain.Returned(o.Items[0].ReservationID) != 1 {
		t.Fatalf("%d calls for %d units, want 1 for 1", r.domain.Calls.Return, r.domain.Returned(o.Items[0].ReservationID))
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM orders WHERE id = $1 AND updated_at > delivered_at`, o.ID); n != 1 {
		t.Fatal("the answer did not touch the order")
	}
}

func TestNoneCanBeSoldAgain(t *testing.T) {
	r := newBackRig(t)
	o := r.sold()
	u := r.returned(o)
	state, err := r.say(o, u.ReturnID, 0, 0)
	if err != nil || state != orderv1.UndoStockState_UNDO_STOCK_STATE_WRITTEN_OFF {
		t.Fatalf("say = %v, %v", state, err)
	}
	if err := r.svc.SweepOwedStock(t.Context(), time.Now()); err != nil {
		t.Fatal(err)
	}
	r.wantState(u.ReturnID, orderv1.UndoStockState_UNDO_STOCK_STATE_WRITTEN_OFF)
	r.wantStock(7, 9)
	if r.domain.Calls.Return != 0 {
		t.Fatalf("listing was called %d times", r.domain.Calls.Return)
	}
}

func TestTheWordIsGivenOnce(t *testing.T) {
	r := newBackRig(t)
	o := r.sold()
	u := r.returned(o)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = r.say(o, u.ReturnID, int32(i+1), 0)
		}()
	}
	wg.Wait()
	won := 0
	if errs[0] != nil {
		won = 1
	}
	if errs[won] != nil || !errors.Is(errs[1-won], store.ErrGoodsBackRecorded) {
		t.Fatalf("errors = %v", errs)
	}
	_, err := r.say(o, u.ReturnID, 0, 1)
	wantRefused(t, err, store.ErrGoodsBackRecorded)
	r.wantStock(7+int32(won+1), 9)
}

func TestASilentSellerHoldsNothingBack(t *testing.T) {
	r := newBackRig(t)
	o := r.sold()
	u := r.returned(o)
	pool := r.pool
	if _, err := pool.Exec(t.Context(), `UPDATE order_undos SET booking_state = 'booked' WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	returns := store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool), store.WithReturnsClosedOutbox(events.BuildReturnsClosedOutboxRow))
	if _, err := pool.Exec(t.Context(), `UPDATE orders SET status = 4, return_window_ends_at = now() - interval '1 minute' WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if err := closeAll(t.Context(), returns, time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := closedEvents(t, pool, o.ID); n != 1 {
		t.Fatalf("%d OrderReturnsClosed", n)
	}
	got, err := r.orders.UserObligations(t.Context(), o.SellerID)
	if err != nil || got != (store.UserObligations{}) {
		t.Fatalf("obligations = %+v, %v", got, err)
	}
	r.wantState(u.ReturnID, orderv1.UndoStockState_UNDO_STOCK_STATE_WAITING_SELLER)
}

var errListingDown = errors.New("listing is down")
