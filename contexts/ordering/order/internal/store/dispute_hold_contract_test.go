package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func runHoldContract(t *testing.T, f returnFixture) {
	ctx := context.Background()
	const total = 100000
	seller := store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}
	get := func(t *testing.T, id string) store.OrderReturn {
		t.Helper()
		ret, err := f.returns.GetReturn(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return ret
	}
	hold := func(ret store.OrderReturn, id string, now time.Time) error {
		_, err := f.returns.OpenDisputeHold(ctx, store.HoldAsk{ReturnID: ret.ID, OrderID: ret.OrderID, DisputeID: id, BuyerID: ret.BuyerID}, now)
		return err
	}
	confirm := func(ret store.OrderReturn, id string) error {
		return f.returns.ConfirmDispute(ctx, store.DisputeNews{DisputeID: id, OrderID: ret.OrderID, ReturnID: ret.ID, Version: 1, At: time.Now()}, time.Now())
	}
	rule := func(ret store.OrderReturn, id string, end store.HoldEnd) error {
		_, _, err := f.returns.RuleReturn(ctx, store.Ruling{
			DisputeNews: store.DisputeNews{DisputeID: id, OrderID: ret.OrderID, ReturnID: ret.ID, Version: 2, At: time.Now()},
			End:         end,
		}, time.Now())
		return err
	}
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	reported := func(t *testing.T) store.OrderReturn {
		t.Helper()
		o, err := f.orders.CreateOrder(ctx, store.Order{
			BuyerID: uid("b"), SellerID: uid("s"), TotalAmount: total, Currency: "VND", PaymentMethod: store.CodPaymentMethod,
			Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: total}},
		})
		must(t, err)
		shipped(ctx, t, f.orders, o)
		deliver(t, f.orders, o.ID)
		_, err = f.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, "")
		must(t, err)
		ret := newReturn(ctx, t, f, o, total)
		_, err = f.returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, seller)
		must(t, err)
		_, err = refundReturn(ctx, f.returns, ret.ID)
		must(t, err)
		_, err = f.returns.ReportCashPaid(ctx, ret.ID, seller)
		must(t, err)
		return get(t, ret.ID)
	}

	t.Run("open, take over and confirm", func(t *testing.T) {
		ret := rejectedReturn(ctx, t, f, newReturnOrder(ctx, t, f, total), total)
		first, second := uid("d"), uid("d")
		opened := time.Now().Add(-time.Hour)
		must(t, hold(ret, first, opened))
		must(t, hold(ret, second, time.Now()))
		got := get(t, ret.ID)
		if len(got.Holds) != 1 || got.Holds[0].DisputeID != second || got.Disputed ||
			got.Holds[0].OpenedAt.Sub(opened).Abs() > time.Millisecond || got.Holds[0].AwardGoods != total {
			t.Fatalf("holds after the second try = %+v", got.Holds)
		}
		must(t, confirm(ret, second))
		if got := get(t, ret.ID); len(got.Holds) != 1 || !got.Disputed || got.Holds[0].ConfirmedAt == nil || got.Holds[0].Version != 1 {
			t.Fatalf("holds after the announcement = %+v", got.Holds)
		}
		wantRefused(t, hold(ret, uid("d"), time.Now()), store.ErrDisputeOpen)
		wantRefused(t, confirm(ret, first), store.ErrDisputeOther)
		other := rejectedReturn(ctx, t, f, newReturnOrder(ctx, t, f, total), total)
		wantRefused(t, hold(other, second, time.Now()), store.ErrDisputeIDTaken)
		wantRefused(t, confirm(other, second), store.ErrDisputeIDTaken)
		_, _, err := f.returns.RuleReturn(ctx, store.Ruling{
			DisputeNews: store.DisputeNews{DisputeID: second, OrderID: other.OrderID, ReturnID: other.ID, Version: 2, At: time.Now()},
			End:         store.HoldRuledForSeller,
		}, time.Now())
		wantRefused(t, err, store.ErrDisputeIDTaken)
	})

	t.Run("close after 24 hours and sweep after the time given back", func(t *testing.T) {
		ret := reported(t)
		id := uid("d")
		must(t, hold(ret, id, time.Now().Add(-25*time.Hour)))
		wantRefused(t, f.returns.CloseDisputeHold(ctx, ret.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "early", time.Now().Add(-2*time.Hour)), store.ErrHoldNotClosable)
		wantRefused(t, sweepErr(ctx, f.returns, ret.ID), store.ErrReturnStatusConflict)
		must(t, f.returns.CloseDisputeHold(ctx, ret.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "no dispute", time.Now()))
		got := get(t, ret.ID)
		if got.Holds.Open() != nil || got.Holds[0].End != store.HoldClosedByStaff || got.Holds[0].Until == nil || !got.Holds[0].Until.After(time.Now()) {
			t.Fatalf("holds after the close = %+v", got.Holds)
		}
		wantRefused(t, sweepErr(ctx, f.returns, ret.ID), store.ErrReturnStatusConflict)
		wantRefused(t, hold(ret, id, time.Now()), store.ErrDisputeIDTaken)
	})

	t.Run("confirm the cash of a disputed return", func(t *testing.T) {
		ret := reported(t)
		id := uid("d")
		must(t, hold(ret, id, time.Now()))
		must(t, confirm(ret, id))
		if u := get(t, ret.ID).Undo; u == nil || !u.Disputed || len(u.Holds) != 1 {
			t.Fatalf("undo of the disputed cash = %+v", u)
		}
		wantRefused(t, sweepErr(ctx, f.returns, ret.ID), store.ErrReturnStatusConflict)
		_, err := f.returns.ConfirmCash(ctx, ret.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_BUYER})
		must(t, err)
		got := get(t, ret.ID)
		if got.Disputed || got.Holds.Open() != nil || got.Holds[0].End != store.HoldCashConfirmed {
			t.Fatalf("holds after the confirmation = %+v", got.Holds)
		}
	})

	t.Run("7 more days after a claim that held all goods", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, total)
		first := rejectedReturn(ctx, t, f, o, total)
		if got := get(t, first.ID); got.DisputeAgainUntil != nil {
			t.Fatalf("time given at once: %v", got.DisputeAgainUntil)
		}
		rejectedReturn(ctx, t, f, o, total)
		got := get(t, first.ID)
		if got.DisputeAgainUntil == nil || got.DisputeAgainUntil.Sub(time.Now().Add(store.ReturnClaimWindow)).Abs() > time.Minute {
			t.Fatalf("dispute again until = %v", got.DisputeAgainUntil)
		}
	})

	t.Run("7 more days after staff close a hold that held all goods", func(t *testing.T) {
		for _, c := range []struct {
			name  string
			held  int64
			again bool
		}{{"all goods", total, true}, {"a part", total / 2, false}} {
			o := newReturnOrder(ctx, t, f, total)
			other := rejectedReturn(ctx, t, f, o, total/2)
			held := rejectedReturn(ctx, t, f, o, c.held)
			before := get(t, other.ID).DisputeAgainUntil
			must(t, hold(held, uid("d"), time.Now().Add(-25*time.Hour)))
			time.Sleep(20 * time.Millisecond)
			must(t, f.returns.CloseDisputeHold(ctx, held.ID, orderv1.CaseCloseReason_CASE_CLOSE_REASON_AGREED, "no dispute", time.Now()))
			after := get(t, other.ID).DisputeAgainUntil
			again := after != nil && (before == nil || after.After(*before))
			if again != c.again {
				t.Errorf("%s: dispute again until %v, before the close %v", c.name, after, before)
			}
		}
	})
	t.Run("7 more days after a lost dispute whose hold held all goods", func(t *testing.T) {
		for _, c := range []struct {
			name      string
			held      int64
			end       store.HoldEnd
			confirmed bool
			again     bool
		}{
			{"ruled for the seller", total, store.HoldRuledForSeller, true, true},
			{"dispute rejected", total, store.HoldDisputeRejected, true, true},
			{"never confirmed", total, store.HoldRuledForSeller, false, true},
			{"a part", total / 2, store.HoldRuledForSeller, true, false},
		} {
			o := newReturnOrder(ctx, t, f, total)
			other := rejectedReturn(ctx, t, f, o, total/2)
			held := rejectedReturn(ctx, t, f, o, c.held)
			before := get(t, other.ID).DisputeAgainUntil
			own := get(t, held.ID).DisputeAgainUntil
			id := uid("d")
			must(t, hold(held, id, time.Now()))
			if c.confirmed {
				must(t, confirm(held, id))
			}
			time.Sleep(20 * time.Millisecond)
			must(t, rule(held, id, c.end))
			after := get(t, other.ID).DisputeAgainUntil
			again := after != nil && (before == nil || after.After(*before))
			if again != c.again {
				t.Errorf("%s: dispute again until %v, before the ruling %v", c.name, after, before)
			}
			if got := get(t, held.ID).DisputeAgainUntil; (got == nil) != (own == nil) || got != nil && !got.Equal(*own) {
				t.Errorf("%s: the lost return has %v, before %v", c.name, got, own)
			}
		}
	})

	t.Run("two lost disputes do not prolong each other", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, total)
		first := rejectedReturn(ctx, t, f, o, total)
		second := rejectedReturn(ctx, t, f, o, total)
		lose := func(ret store.OrderReturn) {
			id := uid("d")
			must(t, hold(ret, id, time.Now()))
			must(t, confirm(ret, id))
			time.Sleep(20 * time.Millisecond)
			must(t, rule(ret, id, store.HoldRuledForSeller))
		}
		lose(first)
		before := get(t, first.ID).DisputeAgainUntil
		lose(second)
		after := get(t, first.ID).DisputeAgainUntil
		if (after == nil) != (before == nil) || after != nil && !after.Equal(*before) {
			t.Fatalf("the first return moved from %v to %v", before, after)
		}
		wantRefused(t, hold(first, uid("d"), time.Now()), store.ErrDisputeNotAllowed)
		wantRefused(t, hold(second, uid("d"), time.Now()), store.ErrDisputeNotAllowed)
	})
}

func sweepErr(ctx context.Context, returns store.ReturnRepository, id string) error {
	_, err := returns.FinishReportedCash(ctx, id)
	return err
}

func TestHoldContract_Postgres(t *testing.T) {
	pool := pgPool(t)
	runHoldContract(t, returnFixture{
		orders:  store.NewPostgresOrderRepository(pool, newOutbox(t, pool)),
		returns: store.NewPostgresReturnRepository(pool, newOutbox(t, pool), store.WithReturnUndoOutbox(fakeReturnOutbox)),
	})
}

func TestHoldContract_Fake(t *testing.T) {
	orders := fake.NewInMemoryOrderRepository()
	returns := fake.NewInMemoryReturnRepository()
	returns.SetOrderSource(orders)
	runHoldContract(t, returnFixture{orders: orders, returns: returns})
}
