package store_test

import (
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const cashSaleRounds = 60

func newCashSaleRig(t *testing.T) *toldRig {
	t.Helper()
	r := &toldRig{undoRig: &undoRig{t: t, pool: pgPool(t)}}
	ob := newOutbox(t, r.pool)
	r.orders = store.NewPostgresOrderRepository(r.pool, ob, store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithCompletedOutbox(events.BuildCompletedOutboxRow))
	r.returns = store.NewPostgresReturnRepository(r.pool, ob, store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	return r
}

func (r *toldRig) deliveredCash(change ...func(*store.Order)) store.Order {
	r.t.Helper()
	o := r.order(false, append([]func(*store.Order){func(o *store.Order) { o.PaymentMethod = store.CodPaymentMethod }}, change...)...)
	o = r.ship(o)
	deliver(r.t, r.orders, o.ID)
	return o
}

func (r *toldRig) complete(orderID string) error {
	_, err := r.orders.UpdateOrderStatusFrom(r.t.Context(), orderID, store.OrderStatusCompleted,
		[]store.OrderStatus{store.OrderStatusShipped}, "")
	return err
}

func (r *toldRig) completion(orderID string) *orderv1.OrderCompleted {
	r.t.Helper()
	got := toldEvents[orderv1.OrderCompleted](r, orderID)
	if len(got) != 1 {
		r.t.Fatalf("%d completions of order %s", len(got), orderID)
	}
	return got[0]
}

func (r *toldRig) decision(orderID string) *orderv1.UndoDecided {
	r.t.Helper()
	got := toldEvents[orderv1.UndoDecided](r, orderID)
	if len(got) != 1 {
		r.t.Fatalf("%d decisions of order %s", len(got), orderID)
	}
	return got[0]
}

func TestACompletionAndAReturnCountTheGoodsOnce(t *testing.T) {
	r := newCashSaleRig(t)
	var before, after int
	for round := range cashSaleRounds {
		var o store.Order
		var amount int64
		vouchers := round%3 == 2
		switch round % 3 {
		case 0:
			o = r.deliveredCash()
			amount = 82396
		case 1:
			o = r.deliveredCash()
			amount = o.GoodsPaid + o.ShippingPaid
		default:
			o = r.deliveredCash(vouchersPaidGoods)
			amount = o.ShippingPaid
		}
		ret := r.pendingReturn(o, amount)
		if _, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, run := range []func() error{
			func() error { return r.complete(o.ID) },
			func() error {
				_, err := r.returns.RefundReturn(t.Context(), ret.ID, bySeller)
				return err
			},
		} {
			wg.Go(func() {
				<-start
				if err := run(); err != nil {
					t.Error(err)
				}
			})
		}
		close(start)
		wg.Wait()
		if t.Failed() {
			t.FailNow()
		}

		var goodsPaid, undone int64
		var completedAt time.Time
		if err := r.pool.QueryRow(t.Context(), `SELECT goods_paid, undone_goods, completed_at FROM orders WHERE id = $1`, o.ID).
			Scan(&goodsPaid, &undone, &completedAt); err != nil {
			t.Fatal(err)
		}
		sale, undo := r.completion(o.ID), r.decision(o.ID)
		counted := undo.GetCashSaleAt() == nil
		if counted {
			before++
		} else {
			after++
			if !undo.GetCashSaleAt().AsTime().Equal(completedAt) {
				t.Fatalf("round %d: cash_sale_at = %v, completed at %v", round, undo.GetCashSaleAt().AsTime(), completedAt)
			}
		}
		if sale.GetGoodsPaid() != goodsPaid || len(sale.GetItems()) != 1 {
			t.Fatalf("round %d: the completion has %d goods paid of %d and %d lines", round, sale.GetGoodsPaid(), goodsPaid, len(sale.GetItems()))
		}
		wantUndone := int64(0)
		if counted {
			wantUndone = undo.GetGoodsValue()
		}
		if sale.GetGoodsUndone() != wantUndone || !counted && undo.GetGoodsUndone() != undone {
			t.Fatalf("round %d: the completion takes off %d, the undo before it is %v of %d, the row holds %d",
				round, sale.GetGoodsUndone(), counted, undo.GetGoodsValue(), undone)
		}
		if wantClosed := counted && round%3 != 0; sale.GetGoodsClosed() != wantClosed {
			t.Fatalf("round %d: goods_closed = %v, want %v (vouchers %v)", round, sale.GetGoodsClosed(), wantClosed, vouchers)
		}
	}
	t.Logf("%d decisions before the completion, %d after it", before, after)
}

func TestACashCompletionReadsTheClosedGoodsFromTheUndos(t *testing.T) {
	r := newCashSaleRig(t)
	for name, closes := range map[string]bool{"kept": false, "closed": true} {
		o := r.deliveredCash(vouchersPaidGoods)
		goodwill, shipping := o.ShippingPaid, o.ShippingPaid
		if closes {
			ret := r.pendingReturn(o, shipping)
			if _, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
				t.Fatal(err)
			}
			if _, err := r.returns.RefundReturn(t.Context(), ret.ID, bySeller); err != nil {
				t.Fatal(err)
			}
		} else if _, err := r.goodwill(o.ID, uid("g"), 0, goodwill); err != nil {
			t.Fatal(err)
		}
		if err := r.complete(o.ID); err != nil {
			t.Fatal(err)
		}
		if got := r.completion(o.ID); got.GetGoodsClosed() != closes || got.GetGoodsPaid() != 0 {
			t.Errorf("%s: goods_closed = %v with %d goods paid, want %v", name, got.GetGoodsClosed(), got.GetGoodsPaid(), closes)
		}
	}
}
