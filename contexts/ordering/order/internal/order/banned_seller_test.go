package order_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	bannedSeller = "s-banned"
	raceStep     = 100 * time.Microsecond
	unavailable  = int32(orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE)
)

type banRig struct {
	pg      *pgOutbox
	orders  *store.PostgresOrderRepository
	returns *store.PostgresReturnRepository
	sagas   *store.PostgresSagaRepository
	domain  *upstreamtest.Domain
	flash   *holdFake
	promo   *fulPromo
	svc     *order.OrderService
}

func newBanRig(t *testing.T) *banRig {
	t.Helper()
	pg := newPGOutbox(t.Context(), t)
	r := &banRig{
		pg: pg, sagas: pg.sagas(), flash: &holdFake{}, promo: newFulPromo(),
		domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 100}),
		orders: pg.orders(
			store.WithPaidOutbox(BuildPaidOutboxRow),
			store.WithCancelledOutbox(BuildCancelledOutboxRow),
			store.WithAutoCompleteAfter(rcAutoComplete)),
		returns: pg.returns(
			store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
			store.WithReturnAutoApproveAfter(rcAutoApprove),
			store.WithReturnAutoRefundAfter(3*24*time.Hour)),
	}
	r.svc = r.replica(t)
	return r
}

func (r *banRig) replica(t *testing.T) *order.OrderService {
	t.Helper()
	return newSvc(t, r.orders, nil, r.returns, r.pg.shipments(), r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithOrderFlashSaleClient(r.flash), order.WithPromotionClient(r.promo),
		order.WithReleaseRetry(time.Second, 1, time.Millisecond))
}

func (r *banRig) place(t *testing.T, seller string, method int32, path ...store.OrderStatus) string {
	t.Helper()
	return r.placeWith(t, store.Order{SellerID: seller, PaymentMethod: method}, path...)
}

func (r *banRig) placeWith(t *testing.T, o store.Order, path ...store.OrderStatus) string {
	t.Helper()
	ctx := context.Background()
	o.BuyerID, o.TotalAmount, o.Currency = "b1", 5000, "VND"
	o.Items = []store.OrderItem{{ListingID: "lst_1", Quantity: 1, UnitPrice: 5000}}
	saved, err := r.orders.CreateOrder(ctx, sendable(o))
	if err != nil {
		t.Fatal(err)
	}
	from := store.OrderStatusPending
	for _, to := range path {
		code := ""
		switch to {
		case store.OrderStatusShipped:
			code = "TRK-" + saved.ID
		case store.OrderStatusCompleted:
			deliver(t, r.orders, saved.ID)
		}
		if _, err := r.orders.UpdateOrderStatusFrom(ctx, saved.ID, to, []store.OrderStatus{from}, code); err != nil {
			t.Fatal(err)
		}
		from = to
	}
	return saved.ID
}

func (r *banRig) hold(t *testing.T, orderID string) string {
	t.Helper()
	ctx := context.Background()
	sg, _, err := r.sagas.CreateSaga(ctx, store.Saga{BuyerID: "b1"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.sagas.CreateReservation(ctx, store.Reservation{
		ID: "res-" + orderID, SagaID: sg.ID, BuyerID: "b1", ListingID: "lst_1", Quantity: 1,
		Status: store.ReservationStatusReserved, ExpiresAt: time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.domain.ReserveStock(ctx, reserveReq(res)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.domain.CommitReservation(ctx, &listingv1.CommitReservationRequest{ReservationId: res.ID}); err != nil {
		t.Fatal(err)
	}
	if err := r.sagas.CommitReservation(ctx, res.ID, orderID); err != nil {
		t.Fatal(err)
	}
	if err := r.sagas.UpdateSagaStatus(ctx, sg.ID, store.SagaStatusCompleted); err != nil {
		t.Fatal(err)
	}
	return res.ID
}

func (r *banRig) setBan(t *testing.T, banned bool) {
	t.Helper()
	if err := r.orders.SetSellerBanned(context.Background(), bannedSeller, banned, time.Now()); err != nil {
		t.Fatal(err)
	}
}

func (r *banRig) sweep() { r.svc.SweepLifecycle(context.Background(), time.Now()) }

func (r *banRig) get(t *testing.T, id string) store.Order {
	t.Helper()
	o, err := r.orders.GetOrder(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func (r *banRig) facts(t *testing.T, id string) []*orderv1.OrderCancelled {
	t.Helper()
	var out []*orderv1.OrderCancelled
	for _, row := range r.pg.EnqueuedRows(t.Context()) {
		if row.AggregateID != id || row.EventType != OrderCancelledEventType {
			continue
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(row.Payload, &env); err != nil {
			t.Fatal(err)
		}
		var ev orderv1.OrderCancelled
		if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
			t.Fatal(err)
		}
		out = append(out, &ev)
	}
	return out
}

func (r *banRig) wantCancelled(t *testing.T, id string, previous orderv1.OrderStatus) {
	t.Helper()
	if o := r.get(t, id); o.Status != store.OrderStatusCancelled || o.CancelReason != unavailable {
		t.Fatalf("order: status %v reason %d, want Cancelled because the seller is unavailable", o.Status, o.CancelReason)
	}
	f := r.facts(t, id)
	if len(f) != 1 || f[0].GetPreviousStatus() != previous || f[0].GetReasonCode() != orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE {
		t.Fatalf("OrderCancelled = %v, want one from %v", f, previous)
	}
}

func (r *banRig) wantKept(t *testing.T, id string, want store.OrderStatus) {
	t.Helper()
	if o := r.get(t, id); o.Status != want || len(r.facts(t, id)) != 0 {
		t.Fatalf("order: status %v with %d OrderCancelled, want %v and none", o.Status, len(r.facts(t, id)), want)
	}
}

func TestSweepCancelsEveryUnshippedOrderOfABannedSeller(t *testing.T) {
	r := newBanRig(t)
	paidOrder := r.place(t, bannedSeller, onlineMethod, store.OrderStatusPaid)
	unpaid := r.place(t, bannedSeller, onlineMethod)
	cash := r.place(t, bannedSeller, store.CodPaymentMethod)
	legacy := r.place(t, bannedSeller, 0)
	shipped := r.place(t, bannedSeller, onlineMethod, store.OrderStatusPaid, store.OrderStatusShipped)
	completed := r.place(t, bannedSeller, store.CodPaymentMethod, store.OrderStatusShipped, store.OrderStatusCompleted)
	other := r.place(t, "s-other", onlineMethod, store.OrderStatusPaid)
	for _, id := range []string{paidOrder, cash, shipped} {
		r.hold(t, id)
	}
	r.setBan(t, true)

	r.sweep()
	r.sweep()

	r.wantCancelled(t, paidOrder, orderv1.OrderStatus_ORDER_STATUS_PAID)
	for _, id := range []string{unpaid, cash, legacy} {
		r.wantCancelled(t, id, orderv1.OrderStatus_ORDER_STATUS_PENDING)
	}
	r.wantKept(t, shipped, store.OrderStatusShipped)
	r.wantKept(t, completed, store.OrderStatusCompleted)
	r.wantKept(t, other, store.OrderStatusPaid)
	if n := r.domain.Stock("lst_1"); n != 99 {
		t.Fatalf("stock = %d, want 99: every unit back but the shipped one", n)
	}
}

func TestSweepKeepsTheOrdersOfASellerWhoIsNotBanned(t *testing.T) {
	r := newBanRig(t)
	paidOrder := r.place(t, bannedSeller, onlineMethod, store.OrderStatusPaid)
	cash := r.place(t, bannedSeller, store.CodPaymentMethod)
	r.setBan(t, false)
	r.sweep()
	r.wantKept(t, paidOrder, store.OrderStatusPaid)
	r.wantKept(t, cash, store.OrderStatusPending)
}

func TestOrdersPlacedOrPaidAfterTheBanAreCancelledUntilItIsLifted(t *testing.T) {
	r := newBanRig(t)
	r.setBan(t, true)
	r.sweep()
	late := r.place(t, bannedSeller, store.CodPaymentMethod)
	latePaid := r.place(t, bannedSeller, onlineMethod, store.OrderStatusPaid)
	r.sweep()
	r.wantCancelled(t, late, orderv1.OrderStatus_ORDER_STATUS_PENDING)
	r.wantCancelled(t, latePaid, orderv1.OrderStatus_ORDER_STATUS_PAID)

	r.setBan(t, false)
	fresh := r.place(t, bannedSeller, store.CodPaymentMethod)
	r.sweep()
	r.wantKept(t, fresh, store.OrderStatusPending)
	r.wantCancelled(t, late, orderv1.OrderStatus_ORDER_STATUS_PENDING)
}

func TestBanPassHandlesOneBatchPerTickAndReplicasCancelOnce(t *testing.T) {
	r := newBanRig(t)
	ids := make([]string, 150)
	for i := range ids {
		ids[i] = r.place(t, bannedSeller, store.CodPaymentMethod)
	}
	r.setBan(t, true)
	left := func() int {
		got, err := r.orders.ListCancellableOfBannedSellers(context.Background(), 1000)
		if err != nil {
			t.Fatal(err)
		}
		return len(got)
	}
	n, err := r.svc.CancelBannedSellerOrders(context.Background())
	if err != nil || n != 100 || left() != 50 {
		t.Fatalf("first tick cancelled %d (%v) and left %d, want 100 and 50", n, err, left())
	}
	if last := r.get(t, ids[149]).Status; last != store.OrderStatusPending {
		t.Fatalf("the newest order is %v after the first tick, want the oldest first", last)
	}

	var wg sync.WaitGroup
	var done [2]int
	var errs [2]error
	for i, svc := range []*order.OrderService{r.svc, r.replica(t)} {
		wg.Go(func() { done[i], errs[i] = svc.CancelBannedSellerOrders(context.Background()) })
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || done[0]+done[1] != 50 || left() != 0 {
		t.Fatalf("two replicas cancelled %v (%v) and left %d, want 50 together and 0", done, errs, left())
	}
	per := map[string]int{}
	for _, row := range r.pg.EnqueuedRows(t.Context()) {
		if row.EventType == OrderCancelledEventType {
			per[row.AggregateID]++
		}
	}
	for _, id := range ids {
		if per[id] != 1 {
			t.Fatalf("order %s has %d OrderCancelled rows, want 1", id, per[id])
		}
	}
}

func TestBanPassStopsWhenItsContextEnds(t *testing.T) {
	r := newBanRig(t)
	for range 5 {
		r.hold(t, r.place(t, bannedSeller, store.CodPaymentMethod))
	}
	r.setBan(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.domain.ReleaseErr = func(string) error { cancel(); return nil }
	if n, err := r.svc.CancelBannedSellerOrders(ctx); err != nil || n != 1 {
		t.Fatalf("cancelled %d (%v) after the context ended, want 1", n, err)
	}
}

func TestBanPassLeavesPromotionToTheSweeps(t *testing.T) {
	r := newBanRig(t)
	voucher := r.placeWith(t, store.Order{SellerID: bannedSeller, PaymentMethod: onlineMethod, VoucherCode: "SHOPA"})
	r.setBan(t, true)

	if _, err := r.svc.CancelBannedSellerOrders(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f, v := r.flash.releasedIDs(), r.promo.releases(); len(f)+len(v) != 0 {
		t.Fatalf("the ban pass waited for promotion: flash %v vouchers %v", f, v)
	}
	r.sweep()
	if v := r.promo.releases(); !slices.Equal(v, []string{voucher}) {
		t.Fatalf("voucher releases = %v, want the hold of the unpaid order once", v)
	}
	if err := r.svc.SweepOwedReleases(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if f := r.flash.releasedIDs(); len(f) != 1 || f[0] != order.FlashReservationID(voucher, "lst_1", "") {
		t.Fatalf("flash releases = %v, want the hold of the order once", f)
	}
}

func TestBanPassGoesOnAfterAFailedStockRelease(t *testing.T) {
	r := newBanRig(t)
	first, second := r.place(t, bannedSeller, store.CodPaymentMethod), r.place(t, bannedSeller, store.CodPaymentMethod)
	r.hold(t, first)
	r.hold(t, second)
	r.setBan(t, true)
	r.domain.ReleaseErr = func(id string) error {
		if id == "res-"+first {
			return status.Error(codes.Unavailable, "listing down")
		}
		return nil
	}
	r.sweep()
	r.wantCancelled(t, first, orderv1.OrderStatus_ORDER_STATUS_PENDING)
	r.wantCancelled(t, second, orderv1.OrderStatus_ORDER_STATUS_PENDING)
	if n := r.domain.Stock("lst_1"); n != 99 {
		t.Fatalf("stock = %d, want 99 while one release is parked", n)
	}
	r.domain.ReleaseErr = nil
	if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := r.domain.Stock("lst_1"); n != 100 {
		t.Fatalf("stock = %d, want the parked release retried", n)
	}
}

func TestPaymentExpiryNeverCancelsAPaidOrder(t *testing.T) {
	r := newBanRig(t)
	id := r.place(t, bannedSeller, onlineMethod, store.OrderStatusPaid)
	_, err := r.svc.CancelOrderWithReason(context.Background(), id, orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED)
	if !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("err = %v, want ErrInvalidStatus", err)
	}
	r.wantKept(t, id, store.OrderStatusPaid)
}

func TestShippingRacesTheBanWithOneWinner(t *testing.T) {
	r := newBanRig(t)
	r.setBan(t, true)
	for round := range 50 {
		id := r.place(t, bannedSeller, onlineMethod, store.OrderStatusPaid)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var shipErr, banErr error
		var cancelled int
		wg.Go(func() {
			<-start
			time.Sleep(time.Duration(round%2) * raceStep)
			_, shipErr = r.svc.CreateShipment(context.Background(), id)
		})
		wg.Go(func() { <-start; cancelled, banErr = r.svc.CancelBannedSellerOrders(context.Background()) })
		close(start)
		wg.Wait()

		if banErr != nil {
			t.Fatalf("round %d: a lost race failed the pass: %v", round, banErr)
		}
		if (shipErr == nil) == (cancelled == 1) {
			t.Fatalf("round %d: ship error %v and %d cancelled, want one winner", round, shipErr, cancelled)
		}
		var shipments int
		if err := r.pg.pool.QueryRow(t.Context(), `SELECT count(*) FROM shipments WHERE order_id = $1`, id).Scan(&shipments); err != nil {
			t.Fatal(err)
		}
		if shipErr == nil {
			r.wantKept(t, id, store.OrderStatusShipped)
			if shipments != 1 {
				t.Fatalf("round %d: %d shipments of the shipped order, want 1", round, shipments)
			}
			continue
		}
		if !errors.Is(shipErr, order.ErrInvalidStatus) {
			t.Fatalf("round %d: ship error = %v, want ErrInvalidStatus", round, shipErr)
		}
		r.wantCancelled(t, id, orderv1.OrderStatus_ORDER_STATUS_PAID)
		if shipments != 0 {
			t.Fatalf("round %d: %d shipments of the cancelled order, want 0", round, shipments)
		}
	}
}

func TestPaymentRacesTheBanAndTheFactNamesTheStatusItWasCancelledFrom(t *testing.T) {
	r := newBanRig(t)
	r.setBan(t, true)
	for round := range 50 {
		id := r.place(t, bannedSeller, onlineMethod)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var payErr, banErr error
		wg.Go(func() {
			<-start
			time.Sleep(time.Duration(round%2) * raceStep)
			_, payErr = r.orders.UpdateOrderStatusFrom(context.Background(), id, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, "")
		})
		wg.Go(func() { <-start; _, banErr = r.svc.CancelBannedSellerOrders(context.Background()) })
		close(start)
		wg.Wait()
		if banErr != nil {
			t.Fatalf("round %d: %v", round, banErr)
		}
		if _, err := r.svc.CancelBannedSellerOrders(context.Background()); err != nil {
			t.Fatal(err)
		}
		previous := orderv1.OrderStatus_ORDER_STATUS_PAID
		if payErr != nil {
			if !errors.Is(payErr, store.ErrStatusConflict) {
				t.Fatalf("round %d: payment error = %v, want a status conflict", round, payErr)
			}
			previous = orderv1.OrderStatus_ORDER_STATUS_PENDING
		}
		r.wantCancelled(t, id, previous)
	}
}

func TestABanDoesNotDisturbReturnsOfShippedOrders(t *testing.T) {
	r := newBanRig(t)
	ctx := context.Background()
	request := func(orderID string, approve bool) string {
		t.Helper()
		ret, err := r.returns.CreateReturn(ctx, store.OrderReturn{
			OrderID: orderID, BuyerID: "b1", SellerID: bannedSeller, Reason: "x", RefundAmount: 1000, Status: store.ReturnStatusPending,
		})
		if err != nil {
			t.Fatal(err)
		}
		if approve {
			if _, err := r.returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
				t.Fatal(err)
			}
		}
		return ret.ID
	}
	online := r.place(t, bannedSeller, onlineMethod, store.OrderStatusPaid, store.OrderStatusShipped)
	silent := r.place(t, bannedSeller, onlineMethod, store.OrderStatusPaid, store.OrderStatusShipped)
	cash := r.place(t, bannedSeller, store.CodPaymentMethod, store.OrderStatusShipped)
	approved, unanswered, cashReturn := request(online, true), request(silent, false), request(cash, true)
	r.setBan(t, true)
	want := func(step, id string, st store.ReturnStatus) {
		t.Helper()
		ret, err := r.returns.GetReturn(ctx, id)
		if err != nil || ret.Status != st {
			t.Fatalf("%s: return is %v (%v), want %v", step, ret.Status, err, st)
		}
	}

	r.sweep()
	want("inside the deadlines", approved, store.ReturnStatusApproved)
	want("inside the deadlines", unanswered, store.ReturnStatusPending)
	r.wantKept(t, online, store.OrderStatusShipped)

	r.svc.SweepLifecycle(ctx, pastDeadline())
	r.svc.SweepLifecycle(ctx, pastDeadline())
	want("past the deadlines", approved, store.ReturnStatusRefundDecided)
	want("past the deadlines", unanswered, store.ReturnStatusRefundDecided)
	want("past the deadlines", cashReturn, store.ReturnStatusRefundDecided)
	for _, id := range []string{online, silent, cash} {
		if o := r.get(t, id); o.Status == store.OrderStatusCancelled || len(r.facts(t, id)) != 0 {
			t.Fatalf("shipped order %s was cancelled: %+v", id, o)
		}
	}
	refunds := map[string]int{}
	for _, row := range r.pg.EnqueuedRows(t.Context()) {
		for _, id := range []string{approved, unanswered, cashReturn} {
			if row.EventID == events.UndoDecidedEventID("return:"+id) && undoChannel(t, row.Payload) == orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER {
				refunds[id]++
			}
		}
	}
	if refunds[approved] != 1 || refunds[unanswered] != 1 || refunds[cashReturn] != 0 {
		t.Fatalf("provider undo rows = %v, want one per online return and none for cash", refunds)
	}
}

func undoChannel(t *testing.T, payload []byte) orderv1.UndoChannel {
	t.Helper()
	var env eventsv1.EventEnvelope
	var ev orderv1.UndoDecided
	if err := proto.Unmarshal(payload, &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		t.Fatal(err)
	}
	return ev.GetChannel()
}
