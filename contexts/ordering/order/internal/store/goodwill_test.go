package store_test

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func (r *undoRig) goodwill(orderID, refundID string, goods, shipping int64) (store.Undo, error) {
	return r.returns.RefundGoodwill(r.t.Context(), orderID, bySeller,
		store.Goodwill{RefundID: refundID, Goods: goods, Shipping: shipping, Note: "late"}, time.Now())
}

func (r *undoRig) mustGoodwill(orderID, refundID string, goods, shipping int64) store.Undo {
	r.t.Helper()
	u, err := r.goodwill(orderID, refundID, goods, shipping)
	if err != nil {
		r.t.Fatal(err)
	}
	return u
}

func (r *undoRig) ship(o store.Order) store.Order {
	r.t.Helper()
	return shipped(r.t.Context(), r.t, r.orders, o)
}

func (r *undoRig) codCompleted(change ...func(*store.Order)) store.Order {
	r.t.Helper()
	o := r.order(false, append([]func(*store.Order){func(o *store.Order) { o.PaymentMethod = store.CodPaymentMethod }}, change...)...)
	o = r.ship(o)
	deliver(r.t, r.orders, o.ID)
	o, err := r.orders.UpdateOrderStatusFrom(r.t.Context(), o.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, "")
	if err != nil {
		r.t.Fatal(err)
	}
	return o
}

func (r *undoRig) wantNothingUndone(orderID string) {
	r.t.Helper()
	if n := countRows(r.t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1`, orderID); n != 0 || r.undone(orderID) != 0 {
		r.t.Fatalf("%d undos and %d undone", n, r.undone(orderID))
	}
}

func vouchersPaidGoods(o *store.Order) {
	o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 30000, 0, 30000, 100000, 100000
}

func wantLeft(t *testing.T, err error, goods, shipping int64) {
	t.Helper()
	var left *store.GoodwillLeft
	if !errors.As(err, &left) || left.Goods != goods || left.Shipping != shipping {
		t.Fatalf("err = %v, want %d goods and %d shipping left", err, goods, shipping)
	}
}

func TestAGoodwillRefundWritesOneUndo(t *testing.T) {
	r := newUndoRig(t)
	o := r.ship(r.order(true))
	r.decide(r.approved(o, 82396).ID)
	r.decided = nil
	u := r.mustGoodwill(o.ID, "R1", 20000, 0)
	if u.ID != "rpc:R1" || u.Seq != 2 || u.Kind != orderv1.UndoKind_UNDO_KIND_GOODWILL || u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER ||
		u.Money != 18275 || u.Xu != 1725 || u.Voucher != 2519 || u.BorneBy != orderv1.UndoBearer_UNDO_BEARER_SELLER || u.ReturnID != "" {
		t.Fatalf("undo = %+v", u)
	}
	if len(r.decided) != 1 || r.decided[0].Undo.Kind != orderv1.UndoKind_UNDO_KIND_GOODWILL || r.decided[0].Undo.BorneBy != orderv1.UndoBearer_UNDO_BEARER_SELLER {
		t.Fatalf("events = %+v", r.decided)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE id = 'rpc:R1' AND note = 'late' AND borne_by = 'seller'`); n != 1 {
		t.Fatalf("%d rows", n)
	}
}

func TestAGoodwillRefundCannotTakeTheValueOfAnOpenReturn(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(true)
	ret, err := requestOnShipped(t.Context(), r.pool, r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", RefundAmount: 300000,
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.goodwill(o.ID, "a", 97001, 0)
	wantLeft(t, err, 97000, 32000)
	r.wantNothingUndone(o.ID)
	r.mustGoodwill(o.ID, "b", 97000, 32000)
	if _, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	if u := r.decide(ret.ID); u.Value != 300000 {
		t.Fatalf("the return gives %d", u.Value)
	}
}

func TestAFullRefundBeforeShippingIsRefused(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(true)
	if _, err := r.goodwill(o.ID, "all", 397000, 0); !errors.Is(err, store.ErrCancelInstead) {
		t.Fatalf("all goods: %v", err)
	}
	r.wantNothingUndone(o.ID)
	r.mustGoodwill(o.ID, "most", 300000, 0)
	if _, err := r.goodwill(o.ID, "rest", 97000, 0); !errors.Is(err, store.ErrCancelInstead) {
		t.Fatalf("the last goods: %v", err)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_type = 'UndoDecided'`); n != 1 || r.undone(o.ID) != 300000 {
		t.Fatalf("%d undone, %d events", r.undone(o.ID), n)
	}
	r.mustGoodwill(o.ID, "fee", 0, 32000)
	r.ship(o)
	if u := r.mustGoodwill(o.ID, "rest", 97000, 0); !u.AllGoodsUndone {
		t.Fatalf("undo = %+v", u)
	}
}

func TestAGoodwillRefundLeavesGoodsThatVouchersPaid(t *testing.T) {
	r := newUndoRig(t)
	paid := func() store.Order { return r.order(true, vouchersPaidGoods) }

	o := paid()
	if _, err := r.goodwill(o.ID, uid("k"), 0, 30000); !errors.Is(err, store.ErrCancelInstead) {
		t.Fatalf("all shipping before shipping: %v", err)
	}
	u := r.mustGoodwill(r.ship(o).ID, uid("k"), 0, 30000)
	if u.Money != 30000 || u.Voucher != 0 || u.AllGoodsUndone {
		t.Fatalf("undo = %+v", u)
	}

	returned := r.ship(paid())
	r.mustGoodwill(returned.ID, uid("k"), 0, 10000)
	rest := r.pendingAll(returned)
	if _, err := r.returns.TransitionReturn(t.Context(), rest.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
		t.Fatal(err)
	}
	if u := r.decide(rest.ID); u.Value != 20000 || u.Voucher != 100000 || !u.AllGoodsUndone {
		t.Fatalf("return = %+v", u)
	}

	cancelled := paid()
	r.mustGoodwill(cancelled.ID, uid("k"), 0, 29999)
	if err := r.cancel(cancelled.ID); err != nil {
		t.Fatal(err)
	}
	last := r.decided[len(r.decided)-1].Undo
	if last.Value != 1 || last.Voucher != 100000 || !last.AllGoodsUndone {
		t.Fatalf("cancel = %+v", last)
	}
}

func TestAGoodwillRefundNeedsAPaidOrder(t *testing.T) {
	r := newUndoRig(t)
	cod := func(o *store.Order) { o.PaymentMethod = store.CodPaymentMethod }
	cancelled := r.order(true)
	if err := r.cancel(cancelled.ID); err != nil {
		t.Fatal(err)
	}
	for name, o := range map[string]store.Order{
		"unpaid online": r.order(false),
		"cash placed":   r.order(false, cod),
		"cash shipped":  r.ship(r.order(false, cod)),
		"cancelled":     cancelled,
	} {
		if _, err := r.goodwill(o.ID, uid("k"), 100, 0); !errors.Is(err, store.ErrOrderNotRefundable) {
			t.Errorf("%s: %v", name, err)
		}
		if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1 AND kind = 'goodwill'`, o.ID); n != 0 {
			t.Errorf("%s: %d undos", name, n)
		}
	}
	if _, err := r.goodwill("nobody", "k", 100, 0); !errors.Is(err, store.ErrOrderNotFound) {
		t.Errorf("unknown order: %v", err)
	}
}

func TestGoodwillAndReturnsAtOnceKeepTheCaps(t *testing.T) {
	r := newUndoRig(t)
	o := r.ship(r.order(true))
	deliver(t, r.orders, o.ID)
	first, second := r.approved(o, 100000), r.approved(o, 100000)
	var wg sync.WaitGroup
	start := make(chan struct{})
	run := func(f func() error) {
		wg.Go(func() {
			<-start
			if err := f(); err != nil {
				var left *store.GoodwillLeft
				if !errors.As(err, &left) && !errors.Is(err, store.ErrReturnExceedsRemainder) && !errors.Is(err, store.ErrNoReturnableRemainder) {
					t.Error(err)
				}
			}
		})
	}
	for range 8 {
		run(func() error { _, err := r.goodwill(o.ID, uid("k"), 40000, 8000); return err })
	}
	for _, id := range []string{first.ID, second.ID} {
		run(func() error { _, err := refundReturn(t.Context(), r.returns, id); return err })
	}
	run(func() error {
		_, err := claimAmount(t.Context(), r.returns, store.OrderReturn{
			OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", RefundAmount: 90000,
		}, time.Now())
		return err
	})
	close(start)
	wg.Wait()
	if n := countRows(t, r.pool, `SELECT count(*) FROM orders o WHERE o.id = $1
		AND o.undone_goods + COALESCE((SELECT SUM(goods_amount) FROM order_returns WHERE order_id = o.id AND status IN (1, 2)), 0) <= o.goods_paid
		AND o.undone_shipping + COALESCE((SELECT SUM(shipping_amount) FROM order_returns WHERE order_id = o.id AND status IN (1, 2)), 0) <= o.shipping_paid`, o.ID); n != 1 {
		t.Fatal("more than was paid is undone and reserved")
	}
}

func TestARepeatedRefundIDRefundsOnce(t *testing.T) {
	r := newUndoRig(t)
	o := r.ship(r.order(true))
	first := r.mustGoodwill(o.ID, "R1", 397000, 32000)
	again := r.mustGoodwill(o.ID, "R1", 397000, 32000)
	if again.ID != first.ID || again.Money != first.Money || again.Xu != first.Xu || again.Voucher != first.Voucher || again.Seq != first.Seq {
		t.Fatalf("%+v then %+v", first, again)
	}

	other := r.ship(r.order(true))
	undos := make([]store.Undo, 8)
	var wg sync.WaitGroup
	for i := range undos {
		wg.Go(func() {
			u, err := r.goodwill(other.ID, "R2", 1000, 0)
			if err != nil {
				t.Error(err)
			}
			undos[i] = u
		})
	}
	wg.Wait()
	for _, u := range undos {
		if u.ID != "rpc:R2" || u.Money != undos[0].Money {
			t.Fatalf("undo = %+v", u)
		}
	}
	for _, id := range []string{o.ID, other.ID} {
		if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1`, id); n != 1 {
			t.Fatalf("%d undos", n)
		}
	}
	if len(r.decided) != 2 {
		t.Fatalf("%d events", len(r.decided))
	}
}

func TestAnAppliedRefundIDIsRefusedForAnotherRefund(t *testing.T) {
	r := newUndoRig(t)
	o, other := r.ship(r.order(true)), r.ship(r.order(true))
	r.mustGoodwill(o.ID, "R1", 1000, 0)
	for name, call := range map[string]func() error{
		"other goods":   func() error { _, err := r.goodwill(o.ID, "R1", 1001, 0); return err },
		"moved amount":  func() error { _, err := r.goodwill(o.ID, "R1", 0, 1000); return err },
		"another order": func() error { _, err := r.goodwill(other.ID, "R1", 1000, 0); return err },
		"another bearer": func() error {
			_, err := r.returns.RefundGoodwill(t.Context(), o.ID, byStaff,
				store.Goodwill{RefundID: "R1", Goods: 1000, Note: "late", BorneBy: orderv1.UndoBearer_UNDO_BEARER_AGORA}, time.Now())
			return err
		},
	} {
		if err := call(); !errors.Is(err, store.ErrRefundIDTaken) {
			t.Errorf("%s: %v", name, err)
		}
	}

	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, id := range []string{o.ID, other.ID} {
		wg.Go(func() { _, errs[i] = r.goodwill(id, "R9", 1000, 0) })
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), store.ErrRefundIDTaken) {
		t.Fatalf("errors = %v", errs)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos`); n != 2 || len(r.decided) != 2 {
		t.Fatalf("%d undos and %d events", n, len(r.decided))
	}
}

func TestGoodsGivenBackLeaveTheSoldCountOnce(t *testing.T) {
	s := newSalesRig(t)
	r := &undoRig{t: t, pool: s.pool, orders: s.orders, returns: s.returns}
	o := s.paidOrderOf("L", 120, 20)
	r.ship(o)
	deliver(t, s.orders, o.ID)
	if _, err := s.orders.UpdateOrderStatusFrom(s.ctx, o.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.settle(s.approvedReturn(o, 60)); err != nil {
		t.Fatal(err)
	}
	r.mustGoodwill(o.ID, uid("k"), 39, 0)
	s.wantSold("L", 2, 2)
	r.mustGoodwill(o.ID, uid("k"), 1, 0)
	s.wantSold("L", 0, 2, 0)
	r.mustGoodwill(o.ID, uid("k"), 0, 20)
	s.wantSold("L", 0, 2, 0)
}

func TestAFailedGoodwillRefundLeavesTheOrderUnchanged(t *testing.T) {
	r := newUndoRig(t)
	online, cash := r.ship(r.order(true)), r.codCompleted()
	before := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events`)
	r.fail = true
	for _, o := range []store.Order{online, cash} {
		if _, err := r.goodwill(o.ID, uid("k"), 1000, 0); err == nil {
			t.Fatal("a refund without its event succeeded")
		}
		r.wantNothingUndone(o.ID)
	}
	r.fail = false
	r.emptyRow = true
	for _, o := range []store.Order{online, cash} {
		if _, err := r.goodwill(o.ID, uid("k"), 1000, 0); err == nil {
			t.Fatal("a refund without its enqueue succeeded")
		}
		r.wantNothingUndone(o.ID)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_returns`); n != 0 {
		t.Fatalf("%d claims", n)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events`); n != before {
		t.Fatalf("%d events, want %d", n, before)
	}
}

func TestACashGoodwillIsAClaimOnTheCash(t *testing.T) {
	r := newUndoRig(t)
	o := r.codCompleted()
	asked := 0
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool),
		store.WithReturnUndoOutbox(func(d store.DecidedUndo) (outbox.Row, []byte, error) {
			return undoRow("UndoDecided", d.Undo.ID, d.Order.ID), []byte("x"), nil
		}),
		store.WithReturnChangedOutbox(func(c store.ReturnChange) (outbox.Row, error) {
			ret, previous := c.Return, c.Previous
			if previous == store.ReturnStatusUnspecified {
				asked++
			}
			return undoRow("ReturnChanged", ret.ID, ret.OrderID), nil
		}))
	u, err := r.returns.RefundGoodwill(t.Context(), o.ID, byStaff, store.Goodwill{RefundID: "R1", Goods: 20000, Note: "late"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH || u.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES ||
		u.Money != 18276 || u.Xu != 1724 || u.Voucher != 2518 || !u.XuOwed {
		t.Fatalf("undo = %+v", u)
	}
	claims, err := r.returns.ListReturnsByOrder(t.Context(), o.ID)
	if err != nil || len(claims) != 1 {
		t.Fatalf("claims = %+v, %v", claims, err)
	}
	c := claims[0]
	if c.ID != u.ReturnID || c.Kind != orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY || c.Status != store.ReturnStatusRefundDecided ||
		c.RefundAmount != 20000 || c.GoodsAmount != 20000 || c.ShippingAmount != 0 || c.Reason != "" || c.AutoApproveAt != nil || c.AutoRefundAt != nil ||
		c.Undo == nil || c.Undo.ID != u.ID {
		t.Fatalf("claim = %+v", c)
	}
	if asked != 0 {
		t.Fatal("a return was asked for")
	}
	r.wantEvents(o.ID, "UndoDecided")
}

func TestAReturnCanAskOnlyForWhatAGoodwillRefundLeft(t *testing.T) {
	r := newUndoRig(t)
	plain := func(o *store.Order) {
		o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 500000, 0, 0, 0, 0
	}
	ask := func(o store.Order, amount int64) (store.OrderReturn, error) {
		return claimAmount(t.Context(), r.returns, store.OrderReturn{OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", RefundAmount: amount}, time.Now())
	}
	o := r.ship(r.order(true, plain))
	deliver(t, r.orders, o.ID)
	r.mustGoodwill(o.ID, uid("k"), 100000, 0)
	if _, err := ask(o, 500000); !errors.Is(err, store.ErrReturnExceedsRemainder) {
		t.Fatalf("the whole order: %v", err)
	}
	if ret, err := ask(o, 400000); err != nil || ret.RefundAmount != 400000 {
		t.Fatalf("the rest = %d, %v", ret.RefundAmount, err)
	}

	rejected := r.ship(r.order(true, plain))
	deliver(t, r.orders, rejected.ID)
	ret, err := ask(rejected, 500000)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	r.mustGoodwill(rejected.ID, uid("k"), 100000, 0)
	ruled, won, err := r.returns.RuleReturn(t.Context(), buyerWins(r.returns, ret.ID), time.Now())
	if err != nil || !won || ruled.Undo.Value != 400000 {
		t.Fatalf("ruling = %+v %v %v", ruled.Undo, won, err)
	}
}

func TestAnOrderCarriesTheSumOfItsGoodwillRefunds(t *testing.T) {
	r := newUndoRig(t)
	o := r.ship(r.order(true))
	r.decide(r.approved(o, 82396).ID)
	r.mustGoodwill(o.ID, uid("k"), 150000, 0)
	r.mustGoodwill(o.ID, uid("k"), 50000, 0)
	got, err := r.orders.GetOrder(t.Context(), o.ID)
	if err != nil || got.DirectRefundedAmount != 200000 {
		t.Fatalf("goodwill refunds = %d, %v", got.DirectRefundedAmount, err)
	}
}

func TestAClaimAskedAgainAfterARejectionIsReservedOnce(t *testing.T) {
	r := newUndoRig(t)
	plain := func(o *store.Order) {
		o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 500000, 0, 0, 0, 0
	}
	twice := r.codCompleted(plain)
	r.rejected(twice, 300000)
	r.rejected(twice, 300000)
	_, err := r.goodwill(twice.ID, uid("k"), 200001, 0)
	wantLeft(t, err, 200000, 0)
	r.mustGoodwill(twice.ID, uid("k"), 200000, 0)

	open := r.codCompleted(plain)
	r.rejected(open, 300000)
	if _, err := requestOnShipped(t.Context(), r.pool, r.returns, store.OrderReturn{
		OrderID: open.ID, BuyerID: open.BuyerID, SellerID: open.SellerID, Reason: "again", RefundAmount: 300000,
	}, 0); err != nil {
		t.Fatal(err)
	}
	_, err = r.goodwill(open.ID, uid("k"), 200001, 0)
	wantLeft(t, err, 200000, 0)
	r.mustGoodwill(open.ID, uid("k"), 200000, 0)
}

func TestARepeatWithAnotherBearerIsRefused(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(true)
	r.mustGoodwill(o.ID, "R1", 20000, 0)
	_, err := r.returns.RefundGoodwill(t.Context(), o.ID, bySeller,
		store.Goodwill{RefundID: "R1", Goods: 20000, Note: "late", BorneBy: orderv1.UndoBearer_UNDO_BEARER_AGORA}, time.Now())
	if !errors.Is(err, store.ErrRefundIDTaken) {
		t.Fatalf("repeat with another bearer = %v", err)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1`, o.ID); n != 1 || len(r.decided) != 1 {
		t.Fatalf("%d undos, %d events", n, len(r.decided))
	}
}

var (
	bySeller = store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}
	byStaff  = store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF}
)

func TestARejectedReturnHoldsOnlyItsFreeUnits(t *testing.T) {
	r := newUndoRig(t)
	o := r.codCompleted(func(in *store.Order) {
		in.TotalAmount, in.XuAmount, in.ShippingFee, in.DiscountAmount, in.PlatformDiscountAmount = 2*linePrice+30000, 0, 30000, 0, 0
		in.Items = []store.OrderItem{
			{ListingID: "first", Quantity: 1, UnitPrice: linePrice},
			{ListingID: "second", Quantity: 1, UnitPrice: linePrice},
		}
	})
	o, err := r.orders.GetOrder(t.Context(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	unit := store.ClaimLine{ItemID: o.Items[0].ID, Quantity: 1}
	create := func(key string) store.OrderReturn {
		t.Helper()
		ret, err := r.returns.CreateReturnCapped(t.Context(), goodsClaim(o, key, unit), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return ret
	}
	rejected := create("one")
	if _, err := r.returns.TransitionReturn(t.Context(), rejected.ID, store.ReturnStatusPending, store.ReturnStatusRejected, bySeller); err != nil {
		t.Fatal(err)
	}
	_, err = r.goodwill(o.ID, uid("k"), 2*linePrice, 30000)
	wantLeft(t, err, linePrice, 30000)
	r.mustGoodwill(o.ID, uid("k"), 0, 30000)

	again := create("two")
	if _, err := r.returns.TransitionReturn(t.Context(), again.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
		t.Fatal(err)
	}
	r.decide(again.ID)
	_, err = r.goodwill(o.ID, uid("k"), 2*linePrice, 0)
	wantLeft(t, err, linePrice, 0)
	r.mustGoodwill(o.ID, uid("k"), linePrice, 0)
}

func TestTheSoldCountStaysUntilEveryUnitOfGoodsThatVouchersPaidIsBack(t *testing.T) {
	s := newSalesRig(t)
	r := &undoRig{t: t, pool: s.pool, orders: s.orders, returns: s.returns}
	o := r.ship(r.order(true, vouchersPaidGoods, func(in *store.Order) {
		in.Items = []store.OrderItem{{ListingID: "L", Quantity: 2, UnitPrice: 50000}}
	}))
	deliver(t, s.orders, o.ID)
	o, err := s.orders.GetOrder(t.Context(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	back := func(key string) {
		t.Helper()
		ret, err := s.returns.CreateReturnCapped(t.Context(), goodsClaim(o, key, store.ClaimLine{ItemID: o.Items[0].ID, Quantity: 1}), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
			t.Fatal(err)
		}
		r.decide(ret.ID)
	}
	reversed := func() int {
		return countRows(t, s.pool, `SELECT count(*) FROM listing_sales_orders WHERE order_id = $1 AND state = 'reversed'`, o.ID)
	}
	back("one")
	if reversed() != 0 {
		t.Fatal("the sold count fell with a unit still with the buyer")
	}
	back("two")
	if reversed() != 1 {
		t.Fatal("the sold count stayed after every unit came back")
	}
}

func TestARejectedReturnDoesNotHoldTheFee(t *testing.T) {
	r := newUndoRig(t)
	setup := func() (store.Order, store.OrderReturn) {
		o := r.codCompleted(workedLines)
		o = r.reread(o)
		rejected := r.ask(goodsClaim(o, "all", unitsOf(o, 0, 3), unitsOf(o, 1, 1)))
		r.move(rejected.ID, store.ReturnStatusRejected)
		return o, rejected
	}
	giveFee := func(o store.Order) {
		t.Helper()
		if _, err := r.returns.RefundGoodwill(t.Context(), o.ID, byStaff,
			store.Goodwill{RefundID: uid("g"), Shipping: 32000, Note: "fee"}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	again, _ := setup()
	r.settle(r.ask(changedMind(goodsClaim(again, "mind", unitsOf(again, 0, 3), unitsOf(again, 1, 1)))).ID)
	giveFee(again)

	money, _ := setup()
	r.settle(r.ask(moneyClaim(money, "money", 397000)).ID)
	giveFee(money)

	ruled, rejected := setup()
	giveFee(ruled)
	r.wantParts(r.rule(rejected.ID), 397000, 0)
	if got := r.undone(ruled.ID); got != 429000 {
		t.Fatalf("%d undone in all", got)
	}
}

func TestAGoodwillRefundAfterEveryUnitOfGoodsThatVouchersPaidCameBack(t *testing.T) {
	s := newSalesRig(t)
	r := &undoRig{t: t, pool: s.pool, orders: s.orders, returns: s.returns}
	o := r.delivered(vouchersPaidGoods, func(in *store.Order) {
		in.Items = []store.OrderItem{{ListingID: "L", Quantity: 2, UnitPrice: 50000}}
	})
	if u := r.mustGoodwill(o.ID, uid("k"), 0, 10000); u.AllGoodsUndone {
		t.Fatalf("goodwill before the return = %+v", u)
	}
	ret := r.ask(changedMind(goodsClaim(o, "all", unitsOf(o, 0, 2))))
	if _, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
		t.Fatal(err)
	}
	if u := r.decide(ret.ID); u.Value != 0 || !u.AllGoodsUndone {
		t.Fatalf("return = %+v", u)
	}
	s.wantSold("L", 0, 2, 0)
	if u := r.mustGoodwill(o.ID, uid("k"), 0, 20000); u.Value != 20000 || !u.AllGoodsUndone {
		t.Fatalf("goodwill after the return = %+v", u)
	}
	s.wantSold("L", 0, 2, 0)
}
