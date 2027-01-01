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

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type undoRig struct {
	t       *testing.T
	pool    *pgxpool.Pool
	orders  *store.PostgresOrderRepository
	returns *store.PostgresReturnRepository

	mu       sync.Mutex
	decided  []store.DecidedUndo
	fail     bool
	emptyRow bool
}

func newUndoRig(t *testing.T) *undoRig {
	t.Helper()
	r := &undoRig{t: t, pool: pgPool(t)}
	build := func(d store.DecidedUndo) (outbox.Row, []byte, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.fail {
			return outbox.Row{}, nil, errors.New("boom")
		}
		r.decided = append(r.decided, d)
		if r.emptyRow {
			return outbox.Row{}, []byte("x"), nil
		}
		return undoRow("UndoDecided", d.Undo.ID, d.Order.ID), []byte("x"), nil
	}
	ob := newOutbox(t, r.pool)
	r.orders = store.NewPostgresOrderRepository(r.pool, ob, store.WithUndoOutbox(build),
		store.WithCancelledOutbox(func(o store.Order) (outbox.Row, error) { return undoRow("OrderCancelled", o.ID, o.ID), nil }))
	r.returns = store.NewPostgresReturnRepository(r.pool, ob, store.WithReturnUndoOutbox(build))
	return r
}

func undoRow(kind, id, orderID string) outbox.Row {
	return outbox.Row{EventID: kind + ":" + id, AggregateType: "Order", AggregateID: orderID, EventType: kind, Payload: []byte("x")}
}

// order places the worked order: 392000 dong, 37000 xu, 32000 shipping and a platform voucher of 50000.
func (r *undoRig) order(paid bool, change ...func(*store.Order)) store.Order {
	r.t.Helper()
	in := store.Order{
		BuyerID: uid("b"), SellerID: uid("s"), TotalAmount: 392000, XuAmount: 37000, ShippingFee: 32000,
		DiscountAmount: 50000, PlatformDiscountAmount: 50000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 447000}},
	}
	for _, c := range change {
		c(&in)
	}
	o, err := r.orders.CreateOrder(r.t.Context(), in)
	if err != nil {
		r.t.Fatal(err)
	}
	if paid {
		if o, err = r.orders.UpdateOrderStatusFrom(r.t.Context(), o.ID, store.OrderStatusPaid, fromPending, ""); err != nil {
			r.t.Fatal(err)
		}
	}
	return o
}

func (r *undoRig) cancel(id string) error {
	_, err := r.orders.UpdateOrderStatusFrom(r.t.Context(), id, store.OrderStatusCancelled, fromPendingPaid, "",
		store.WithCancelReason(int32(orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND)))
	return err
}

func (r *undoRig) approved(o store.Order, amount int64) store.OrderReturn {
	r.t.Helper()
	ret, err := requestOnShipped(r.t.Context(), r.pool, r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", RefundAmount: amount,
	}, 0)
	if err != nil {
		r.t.Fatal(err)
	}
	if ret, err = r.returns.TransitionReturn(r.t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		r.t.Fatal(err)
	}
	return ret
}

func (r *undoRig) decide(id string) store.Undo {
	r.t.Helper()
	ret, err := refundReturn(r.t.Context(), r.returns, id)
	if err != nil {
		r.t.Fatal(err)
	}
	return *ret.Undo
}

func (r *undoRig) events(orderID string) []string {
	r.t.Helper()
	rows, err := r.pool.Query(r.t.Context(), `SELECT event_type FROM order_outbox_events WHERE aggregate_id = $1 ORDER BY ctid`, orderID)
	if err != nil {
		r.t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		r.t.Fatal(err)
	}
	return got
}

func (r *undoRig) wantEvents(orderID string, want ...string) {
	r.t.Helper()
	if got := r.events(orderID); !slices.Equal(got, want) {
		r.t.Fatalf("events = %v, want %v", got, want)
	}
}

func (r *undoRig) undone(orderID string) int64 {
	r.t.Helper()
	o, err := r.orders.GetOrder(r.t.Context(), orderID)
	if err != nil {
		r.t.Fatal(err)
	}
	return o.UndoneGoods + o.UndoneShipping
}

func TestAPaidCancelWritesOneUndoBeforeTheOlderEvent(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(true)
	if err := r.cancel(o.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.cancel(o.ID); !errors.Is(err, store.ErrStatusConflict) {
		t.Fatalf("a second cancel = %v", err)
	}
	if len(r.decided) != 1 {
		t.Fatalf("%d undos", len(r.decided))
	}
	u := r.decided[0].Undo
	if u.ID != "cancel:"+o.ID || u.Seq != 1 || u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER || u.Actor != orderv1.UndoActor_UNDO_ACTOR_BUYER ||
		u.Goods != 397000 || u.Shipping != 32000 || u.Money != 392000 || u.Xu != 37000 || u.Voucher != 50000 {
		t.Fatalf("undo = %+v", u)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1 AND id = $2`, o.ID, u.ID); n != 1 {
		t.Fatalf("%d rows", n)
	}
	r.wantEvents(o.ID, "UndoDecided", "OrderCancelled")
}

func TestAnUnpaidCancelRecordsWhatWasNeverCollected(t *testing.T) {
	r := newUndoRig(t)
	cod := func(o *store.Order) { o.PaymentMethod = store.CodPaymentMethod }
	vouchers := func(o *store.Order) {
		o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 0, 0, 30000, 130000, 130000
	}
	for _, o := range []store.Order{r.order(false), r.order(false, cod), r.order(false, vouchers)} {
		if err := r.cancel(o.ID); err != nil {
			t.Fatal(err)
		}
	}
	for i, d := range r.decided {
		u := d.Undo
		want, value, voucher := orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOT_COLLECTED, int64(429000), int64(50000)
		if i == 2 {
			want, value, voucher = orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND, 0, 130000
		}
		if u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_NONE || u.MoneyState != want || u.Value != value || u.Voucher != voucher {
			t.Errorf("undo %d = %+v", i, u)
		}
	}
}

func TestAReturnByAmountTakesGoodsFirst(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(true)
	first := r.mustGoodwill(r.ship(o).ID, uid("k"), 82396, 0)
	rest := r.pendingAll(o)
	if _, err := r.returns.TransitionReturn(t.Context(), rest.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
		t.Fatal(err)
	}
	second := r.decide(rest.ID)
	if first.Goods != 82396 || first.Shipping != 0 || first.AllGoodsUndone || first.Seq != 1 ||
		second.Goods != 314604 || second.Shipping != 32000 || !second.AllGoodsUndone || second.Seq != 2 {
		t.Fatalf("undos = %+v and %+v", first, second)
	}
	r.wantEvents(o.ID, "UndoDecided", "UndoDecided")
}

func TestACashReturnIsTheSameProcess(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(false)
	u := r.decide(r.approved(o, 82396).ID)
	if u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH || u.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES ||
		u.Goods != 82396 || u.Xu != 7106 || u.Voucher != 10377 {
		t.Fatalf("undo = %+v", u)
	}
	r.wantEvents(o.ID, "UndoDecided")
}

func TestAFailedUndoRollsTheDecisionBack(t *testing.T) {
	r := newUndoRig(t)
	cancelled, returned := r.order(true), r.order(true)
	ret := r.approved(returned, 82396)
	r.fail = true
	if err := r.cancel(cancelled.ID); err == nil {
		t.Fatal("the cancel succeeded")
	}
	if _, err := refundReturn(t.Context(), r.returns, ret.ID); err == nil {
		t.Fatal("the decision succeeded")
	}
	o, err := r.orders.GetOrder(t.Context(), cancelled.ID)
	if err != nil || o.Status != store.OrderStatusPaid || r.undone(o.ID) != 0 || r.undone(returned.ID) != 0 {
		t.Fatalf("order = %+v, %v", o, err)
	}
	got, err := r.returns.GetReturn(t.Context(), ret.ID)
	if err != nil || got.Status != store.ReturnStatusApproved || got.Undo != nil {
		t.Fatalf("return = %+v, %v", got, err)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events`); n != 0 {
		t.Fatalf("%d events", n)
	}
}

func TestDecisionsAtOnceWriteOneUndo(t *testing.T) {
	r := newUndoRig(t)
	o := r.order(true)
	ret := r.approved(o, 82396)
	decisions := []func(context.Context) error{
		func(ctx context.Context) error {
			_, err := r.returns.RefundReturn(ctx, ret.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
			return err
		},
		func(ctx context.Context) error {
			_, err := r.returns.RefundReturn(ctx, ret.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM})
			return err
		},
		func(ctx context.Context) error {
			_, _, err := r.returns.RuleReturn(ctx, buyerWins(r.returns, ret.ID), time.Now())
			return err
		},
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 8 {
		wg.Go(func() {
			<-start
			if err := decisions[i%3](t.Context()); err != nil && !errors.Is(err, store.ErrReturnStatusConflict) {
				t.Error(err)
			}
		})
	}
	close(start)
	wg.Wait()
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1`, o.ID); n != 1 || len(r.decided) != 1 {
		t.Fatalf("%d undos and %d events", n, len(r.decided))
	}
}

func (r *undoRig) rejected(o store.Order, amount int64) store.OrderReturn {
	r.t.Helper()
	ret, err := requestOnShipped(r.t.Context(), r.pool, r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", RefundAmount: amount,
	}, 0)
	if err != nil {
		r.t.Fatal(err)
	}
	if ret, err = r.returns.TransitionReturn(r.t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		r.t.Fatal(err)
	}
	return ret
}

func (r *undoRig) rule(id string) store.Undo {
	r.t.Helper()
	ret, _, err := r.returns.RuleReturn(r.t.Context(), buyerWins(r.returns, id), time.Now())
	if err != nil {
		r.t.Fatal(err)
	}
	return *ret.Undo
}

func TestAGoodwillRefundCountsAsUndone(t *testing.T) {
	r := newUndoRig(t)
	o := r.ship(r.order(true))
	r.mustGoodwill(o.ID, "R1", 100000, 0)
	u := r.decide(r.approved(o, 82396).ID)
	r.mustGoodwill(o.ID, "R1", 100000, 0)
	if got := r.undone(o.ID); got != 182396 || u.Before != 100000 || u.Xu != 7107 || u.Money != 75289 {
		t.Fatalf("%d undone, undo = %+v", got, u)
	}
}

func TestARulingGivesWhatAGoodwillRefundLeft(t *testing.T) {
	r := newUndoRig(t)
	o := r.ship(r.order(true, func(o *store.Order) {
		o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = 500000, 0, 0, 0, 0
	}))
	ret := r.rejected(o, 300000)
	r.mustGoodwill(o.ID, uid("k"), 400000, 0)
	r.decided = nil
	u := r.rule(ret.ID)
	if u.Value != 100000 || r.decided[0].AskedValue != 300000 {
		t.Fatalf("undo = %+v, asked %d", u, r.decided[0].AskedValue)
	}
}

func TestAClaimTakesFromShippingWhatItsGoodsNoLongerHave(t *testing.T) {
	r := newUndoRig(t)
	o := r.ship(r.order(true))
	ret := r.rejected(o, 300000)
	r.mustGoodwill(o.ID, uid("k"), 200000, 0)
	u := r.rule(ret.ID)
	if u.Value != 197000 || u.Goods != 197000 || u.Shipping != 0 || !u.AllGoodsUndone || r.undone(o.ID) != 397000 {
		t.Fatalf("undo = %+v", u)
	}
}

func TestAnOrderInsertedWithoutThePaidColumnsCanBeUndone(t *testing.T) {
	r := newUndoRig(t)
	insert := func(id string) {
		mustExec(t, r.pool, `INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, xu_amount, shipping_fee) VALUES ($1, 'b', 's', 1, 900, 100, 30)`, id)
		mustExec(t, r.pool, `INSERT INTO order_items (id, order_id, listing_id, title, quantity, unit_price, position, goods_value) VALUES ($1, $2, 'l', 't', 1, 1000, 1, 970)`, "it-"+id, id)
	}
	insert("cancelled")
	insert("returned")
	if err := r.cancel("cancelled"); err != nil {
		t.Fatal(err)
	}
	returned, err := r.orders.GetOrder(t.Context(), "returned")
	if err != nil {
		t.Fatal(err)
	}
	if ret := r.pendingAll(returned); ret.GoodsAmount != 970 || ret.ShippingAmount != 30 {
		t.Fatalf("return = %+v", ret)
	}
	if got := r.undone("cancelled"); got != 1000 {
		t.Fatalf("%d undone", got)
	}
}

func TestACancelCanBeBorneByAgora(t *testing.T) {
	r := newUndoRig(t)
	cod := func(o *store.Order) { o.PaymentMethod = store.CodPaymentMethod }
	agora := store.WithCancelBearer(orderv1.UndoBearer_UNDO_BEARER_AGORA)
	for i, tc := range []struct {
		order   store.Order
		options []store.StatusOption
		bearer  orderv1.UndoBearer
		channel orderv1.UndoChannel
	}{
		{r.order(true), []store.StatusOption{agora}, orderv1.UndoBearer_UNDO_BEARER_AGORA, orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER},
		{r.order(false, cod), []store.StatusOption{agora}, orderv1.UndoBearer_UNDO_BEARER_AGORA, orderv1.UndoChannel_UNDO_CHANNEL_NONE},
		{r.order(true), nil, orderv1.UndoBearer_UNDO_BEARER_SELLER, orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER},
	} {
		if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), tc.order.ID, store.OrderStatusCancelled, fromPendingPaid, "", tc.options...); err != nil {
			t.Fatal(err)
		}
		u := r.decided[i].Undo
		if u.BorneBy != tc.bearer || u.Channel != tc.channel || u.Goods != 397000 || u.Shipping != 32000 {
			t.Fatalf("undo %d = %+v", i, u)
		}
		if n := countRows(t, r.pool, `SELECT count(*) FROM order_undos WHERE order_id = $1 AND borne_by = $2`, tc.order.ID, enumtext.Of(tc.bearer)); n != 1 {
			t.Fatalf("undo %d: the row does not hold %v", i, tc.bearer)
		}
	}
}
