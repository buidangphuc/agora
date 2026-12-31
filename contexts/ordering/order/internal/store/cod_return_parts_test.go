package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type partsRig struct{ *endingRig }

func newPartsRig(t *testing.T) *partsRig {
	t.Helper()
	r := newEndingRig(t)
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool), store.WithReturnOutbox(fakeReturnOutbox),
		store.WithCodShareReversedOutbox(func(ret store.OrderReturn, _ string) (outbox.Row, error) {
			return outbox.Row{EventID: "reversed-" + ret.ID, AggregateType: "Order", AggregateID: ret.OrderID, EventType: "test", Payload: []byte("x")}, nil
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
	}, o.Value())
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

func (r *partsRig) reversals(id string) int {
	return countRows(r.t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_id = $1`, "reversed-"+id)
}

func TestAnySplitOfReturnsClosesEveryPart(t *testing.T) {
	r := newPartsRig(t)
	rapid.Check(t, func(rt *rapid.T) {
		amounts := rapid.Int64Range(0, 100000)
		cash, xu, platform := 1+amounts.Draw(rt, "cash"), amounts.Draw(rt, "xu"), 1+amounts.Draw(rt, "platform")
		o := r.codOrder(cash, xu, platform)
		var sum store.OrderReturn
		left := cash + xu
		for i := 0; left > 0; i++ {
			amount := left
			if i < 4 {
				amount = rapid.Int64Range(1, left).Draw(rt, "amount")
			}
			ret, err := r.returns.ValueReturn(context.Background(), r.approved(o, amount))
			if err != nil {
				rt.Fatal(err)
			}
			if ret.ValuedAt == nil || ret.CashPart < 0 || ret.XuPart < 0 || ret.VoucherPart < 0 || ret.CashPart+ret.XuPart != amount || ret.XuReturnOwed != (ret.XuPart > 0) {
				rt.Fatalf("return of %d = %+v", amount, ret)
			}
			sum.CashPart += ret.CashPart
			sum.XuPart += ret.XuPart
			sum.VoucherPart += ret.VoucherPart
			left -= amount
		}
		if sum.CashPart != cash || sum.XuPart != xu || sum.VoucherPart != platform {
			rt.Fatalf("the returns sum to %d, %d and %d, want %d, %d and %d", sum.CashPart, sum.XuPart, sum.VoucherPart, cash, xu, platform)
		}
	})
}

func TestThreeWaysAtOnceValueAReturnOnce(t *testing.T) {
	r := newPartsRig(t)
	for range 20 {
		id := r.approved(r.codOrder(60000, 40000, 10000), 50000)
		var wg sync.WaitGroup
		start := make(chan struct{})
		for i := range 3 {
			wg.Go(func() {
				<-start
				var err error
				if i == 0 {
					_, err = r.returns.TransitionReturn(context.Background(), id, store.ReturnStatusApproved, store.ReturnStatusSettledOutside)
				} else {
					_, err = r.returns.ValueReturn(context.Background(), id)
				}
				if err != nil {
					t.Error(err)
				}
			})
		}
		close(start)
		wg.Wait()
		got := r.stored(id)
		if got.Status != store.ReturnStatusSettledOutside || got.CashPart != 30000 || got.XuPart != 20000 || got.VoucherPart != 5000 || got.ValuedAt == nil {
			t.Fatalf("return = %+v, want 30000 cash, 20000 xu and 5000 voucher", got)
		}
		if n := r.reversals(id); n != 1 {
			t.Fatalf("%d reversal events, want 1", n)
		}
	}
}

func TestARejectAgainstTheSweepHasOneWinner(t *testing.T) {
	r := newPartsRig(t)
	reject := func(id string) error {
		_, err := r.returns.TransitionReturn(context.Background(), id, store.ReturnStatusApproved, store.ReturnStatusRejected)
		return err
	}
	for range 20 {
		id := r.approved(r.codOrder(60000, 40000, 0), 50000)
		var rejected, valued error
		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Go(func() { <-start; rejected = reject(id) })
		wg.Go(func() { <-start; _, valued = r.returns.ValueReturn(context.Background(), id) })
		close(start)
		wg.Wait()
		if valued != nil {
			t.Fatal(valued)
		}
		got := r.stored(id)
		switch {
		case rejected == nil && got.Status == store.ReturnStatusRejected && got.ValuedAt == nil && r.reversals(id) == 0:
		case errors.Is(rejected, store.ErrReturnStatusConflict) && got.Status == store.ReturnStatusApproved && got.ValuedAt != nil && r.reversals(id) == 1:
		default:
			t.Fatalf("reject = %v, return = %+v, %d events", rejected, got, r.reversals(id))
		}
	}
	id := r.approved(r.codOrder(60000, 40000, 0), 50000)
	if _, err := r.returns.ValueReturn(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := reject(id); !errors.Is(err, store.ErrReturnStatusConflict) {
		t.Errorf("rejecting a valued return: %v, want ErrReturnStatusConflict", err)
	}
}

func TestAReturnWithoutAShareIsNeverValued(t *testing.T) {
	r := newPartsRig(t)
	online := r.codOrder(60000, 40000, 0)
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), online.ID, store.OrderStatusPaid, fromPending, ""); err != nil {
		t.Fatal(err)
	}
	pending := r.pending(r.codOrder(60000, 40000, 0), 50000)
	for name, id := range map[string]string{
		"cash only":   r.approved(r.codOrder(100000, 0, 0), 50000),
		"paid online": r.approved(online, 50000),
		"pending":     pending.ID,
	} {
		got, err := r.returns.ValueReturn(t.Context(), id)
		if err != nil || got.ValuedAt != nil || got.XuReturnOwed || r.reversals(id) != 0 {
			t.Errorf("%s: %+v, %v, want an untouched return", name, got, err)
		}
	}
	if _, err := r.returns.ValueReturn(t.Context(), "nobody"); !errors.Is(err, store.ErrReturnNotFound) {
		t.Errorf("an unknown return: %v, want ErrReturnNotFound", err)
	}
	cash := r.approved(r.codOrder(100000, 0, 0), 50000)
	if got := r.move(cash, store.ReturnStatusApproved, store.ReturnStatusSettledOutside); got.ValuedAt != nil {
		t.Errorf("a settled cash return = %+v, want no parts", got)
	}
}

func TestAnOrderThatVouchersPaidGivesNoCashPart(t *testing.T) {
	o := store.Order{PlatformDiscountAmount: 130000}
	for _, c := range []struct{ before, amount int64 }{{0, 0}, {0, 1}, {1, 1}} {
		if got := o.PartsOf(c.before, c.amount); got.Xu != 0 || got.Voucher != 0 || got.Cash != c.amount {
			t.Errorf("parts of %d after %d = %+v", c.amount, c.before, got)
		}
	}
}
