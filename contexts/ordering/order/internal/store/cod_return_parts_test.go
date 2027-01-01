package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type partsRig struct{ *endingRig }

func newPartsRig(t *testing.T) *partsRig {
	t.Helper()
	r := newEndingRig(t)
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool), store.WithReturnUndoOutbox(func(d store.DecidedUndo) (outbox.Row, []byte, error) {
		if d.Undo.Channel != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH || d.Undo.Xu+d.Undo.Voucher == 0 {
			return fakeReturnOutbox(d)
		}
		return outbox.Row{EventID: "reversed-" + d.Undo.ReturnID, AggregateType: "Order", AggregateID: d.Order.ID, EventType: "test", Payload: []byte("x")}, []byte("x"), nil
	}))
	return &partsRig{r}
}

func (r *partsRig) codOrder(cash, xu, platform int64) store.Order {
	r.t.Helper()
	o, err := r.orders.CreateOrder(r.t.Context(), store.Order{
		BuyerID: uid("b"), SellerID: uid("s"), TotalAmount: cash, XuAmount: xu, PlatformDiscountAmount: platform, Currency: "VND",
		PaymentMethod: store.CodPaymentMethod, Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: cash + xu + platform}},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	return o
}

func (r *partsRig) approved(o store.Order, amount int64) string {
	r.t.Helper()
	ret, err := requestOnShipped(r.t.Context(), r.pool, r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "damaged", RefundAmount: amount,
	}, 0)
	if err != nil {
		r.t.Fatal(err)
	}
	r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved)
	return ret.ID
}

func (r *partsRig) stored(id string) store.OrderReturn {
	r.t.Helper()
	ret, err := r.returns.GetReturn(r.t.Context(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	return ret
}

func (r *partsRig) refund(id string) store.OrderReturn {
	r.t.Helper()
	ret, err := refundReturn(r.t.Context(), r.returns, id)
	if err != nil {
		r.t.Fatal(err)
	}
	return ret
}

func (r *partsRig) reversals(id string) int {
	return countRows(r.t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_id = $1`, "reversed-"+id)
}

func TestAnySplitOfReturnsClosesEveryPart(t *testing.T) {
	r := newPartsRig(t)
	rapid.Check(t, func(rt *rapid.T) {
		amounts := rapid.Int64Range(0, 100000)
		cash, xu, platform := 1+amounts.Draw(rt, "cash"), amounts.Draw(rt, "xu"), 1+amounts.Draw(rt, "platform")
		o := r.codOrder(cash, xu, platform)
		var money, spent, voucher int64
		left := cash + xu
		for i := 0; left > 0; i++ {
			amount := left
			if i < 4 {
				amount = rapid.Int64Range(1, left).Draw(rt, "amount")
			}
			ret, err := refundReturn(context.Background(), r.returns, r.approved(o, amount))
			if err != nil {
				rt.Fatal(err)
			}
			u := ret.Undo
			if u == nil || u.Money < 0 || u.Xu < 0 || u.Voucher < 0 || u.Money+u.Xu != amount || u.XuOwed != (u.Xu > 0) {
				rt.Fatalf("return of %d = %+v", amount, u)
			}
			money, spent, voucher = money+u.Money, spent+u.Xu, voucher+u.Voucher
			left -= amount
		}
		if money != cash || spent != xu || voucher != platform {
			rt.Fatalf("the returns sum to %d, %d and %d, want %d, %d and %d", money, spent, voucher, cash, xu, platform)
		}
	})
}

func TestThreeWaysAtOnceDecideAReturnOnce(t *testing.T) {
	r := newPartsRig(t)
	for range 20 {
		id := r.approved(r.codOrder(60000, 40000, 10000), 50000)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for _, actor := range []orderv1.UndoActor{orderv1.UndoActor_UNDO_ACTOR_SELLER, orderv1.UndoActor_UNDO_ACTOR_SYSTEM, orderv1.UndoActor_UNDO_ACTOR_DISPUTE} {
			wg.Go(func() {
				<-start
				var err error
				if actor == orderv1.UndoActor_UNDO_ACTOR_DISPUTE {
					_, _, err = r.returns.RuleReturn(context.Background(), buyerWins(r.returns, id), time.Now())
				} else {
					_, err = r.returns.RefundReturn(context.Background(), id, store.By{Role: actor})
				}
				if err != nil && !errors.Is(err, store.ErrReturnStatusConflict) {
					t.Error(err)
				}
			})
		}
		close(start)
		wg.Wait()
		got := r.stored(id)
		if got.Status != store.ReturnStatusRefundDecided || got.Undo == nil || got.Undo.Money != 30000 || got.Undo.Xu != 20000 || got.Undo.Voucher != 5000 {
			t.Fatalf("return = %+v, want 30000 cash, 20000 xu and 5000 voucher", got.Undo)
		}
		if n := r.reversals(id); n != 1 {
			t.Fatalf("%d reversal events, want 1", n)
		}
	}
}

func TestARejectAgainstTheSweepHasOneWinner(t *testing.T) {
	r := newPartsRig(t)
	for range 20 {
		id := r.approved(r.codOrder(60000, 40000, 0), 50000)
		var rejected, decided error
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Go(func() {
			<-start
			_, rejected = r.returns.TransitionReturn(context.Background(), id, store.ReturnStatusApproved, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
		})
		wg.Go(func() { <-start; _, decided = refundReturn(context.Background(), r.returns, id) })
		close(start)
		wg.Wait()
		got := r.stored(id)
		switch {
		case rejected == nil && errors.Is(decided, store.ErrReturnStatusConflict) && got.Status == store.ReturnStatusRejected && got.Undo == nil && r.reversals(id) == 0:
		case decided == nil && errors.Is(rejected, store.ErrReturnStatusConflict) && got.Status == store.ReturnStatusRefundDecided && got.Undo != nil && r.reversals(id) == 1:
		default:
			t.Fatalf("reject = %v, decide = %v, return = %+v, %d events", rejected, decided, got, r.reversals(id))
		}
	}
}

func TestAReturnWithoutAShareReversesNothing(t *testing.T) {
	r := newPartsRig(t)
	online := r.codOrder(60000, 40000, 0)
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), online.ID, store.OrderStatusPaid, fromPending, ""); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{
		"cash only":   r.approved(r.codOrder(100000, 0, 0), 50000),
		"paid online": r.approved(online, 50000),
	} {
		if got := r.refund(id); got.Undo == nil || r.reversals(id) != 0 {
			t.Errorf("%s: %+v, %d events, want an undo and no reversal", name, got, r.reversals(id))
		}
	}
	if _, err := refundReturn(t.Context(), r.returns, "nobody"); !errors.Is(err, store.ErrReturnNotFound) {
		t.Errorf("an unknown return: %v, want ErrReturnNotFound", err)
	}
}
