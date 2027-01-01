package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestAUnitCannotBeReturnedTwice(t *testing.T) {
	const unit = int64(100000)
	for name, askers := range map[string]int{"one after the other": 2, "eight at once": 8} {
		t.Run(name, func(t *testing.T) {
			r := newUndoRig(t)
			o := r.order(true, func(in *store.Order) {
				in.TotalAmount, in.XuAmount, in.ShippingFee, in.DiscountAmount, in.PlatformDiscountAmount = 2*unit, 0, 0, 0, 0
				in.Items = []store.OrderItem{
					{ListingID: "first", Quantity: 1, UnitPrice: unit},
					{ListingID: "second", Quantity: 1, UnitPrice: unit},
				}
			})
			shipped(t.Context(), t, r.orders, o)
			deliver(t, r.orders, o.ID)
			line := store.ClaimLine{ItemID: allLines(t, r.orders, o.ID)[0].ItemID, Quantity: 1}
			claimTheFirstUnit := func(ctx context.Context) error {
				_, err := claimUnits(ctx, r.returns, store.OrderReturn{
					OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", Lines: []store.ClaimLine{line},
				}, time.Now())
				return err
			}

			errs := make([]error, askers)
			if name == "eight at once" {
				var wg sync.WaitGroup
				for i := range errs {
					wg.Go(func() { errs[i] = claimTheFirstUnit(t.Context()) })
				}
				wg.Wait()
			} else {
				for i := range errs {
					errs[i] = claimTheFirstUnit(t.Context())
				}
			}

			accepted := 0
			for _, err := range errs {
				if err == nil {
					accepted++
				}
			}
			if accepted != 1 {
				t.Errorf("claims of the one unit accepted = %d, want 1", accepted)
			}
		})
	}
}

const linePrice = int64(100000)

func twoLines(r *undoRig, t *testing.T) (store.Order, string, string) {
	t.Helper()
	o := r.order(true, func(in *store.Order) {
		in.TotalAmount, in.XuAmount, in.ShippingFee, in.DiscountAmount, in.PlatformDiscountAmount = 2*linePrice, 0, 0, 0, 0
		in.Items = []store.OrderItem{
			{ListingID: "first", Quantity: 1, UnitPrice: linePrice},
			{ListingID: "second", Quantity: 1, UnitPrice: linePrice},
		}
	})
	shipped(t.Context(), t, r.orders, o)
	deliver(t, r.orders, o.ID)
	o, err := r.orders.GetOrder(t.Context(), o.ID)
	if err != nil {
		t.Fatal(err)
	}
	return o, o.Items[0].ID, o.Items[1].ID
}

func moneyClaim(o store.Order, key string, amount int64) store.OrderReturn {
	return store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", RequestKey: key, RefundAmount: amount,
		Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DAMAGED,
	}
}

func goodsClaim(o store.Order, key string, lines ...store.ClaimLine) store.OrderReturn {
	return store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", RequestKey: key, Lines: lines,
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
	}
}

func TestAClaimWithoutGoodsBlocksAReturn(t *testing.T) {
	r := newUndoRig(t)
	o, first, _ := twoLines(r, t)
	create := func(ret store.OrderReturn) (store.OrderReturn, error) {
		return r.returns.CreateReturnCapped(t.Context(), ret, time.Now())
	}
	money, err := create(moneyClaim(o, "money", linePrice))
	if err != nil {
		t.Fatal(err)
	}
	line := store.ClaimLine{ItemID: first, Quantity: 1}
	blocked := func() {
		t.Helper()
		if _, err := create(goodsClaim(o, uid("k"), line)); !errors.Is(err, store.ErrClaimedWithoutGoods) {
			t.Fatalf("a return beside a claim without goods = %v", err)
		}
	}
	blocked()
	if _, err := r.returns.TransitionReturn(t.Context(), money.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
		t.Fatal(err)
	}
	blocked()
	if got := r.decide(money.ID); got.Goods != linePrice || got.Shipping != 0 || len(got.Lines) != 0 {
		t.Fatalf("the claim without goods gives %+v", got)
	}
	blocked()

	other, first, _ := twoLines(r, t)
	again, err := create(moneyClaim(other, "money", linePrice))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.TransitionReturn(t.Context(), again.ID, store.ReturnStatusPending, store.ReturnStatusRejected, bySeller); err != nil {
		t.Fatal(err)
	}
	r.mustGoodwill(other.ID, uid("k"), 1000, 0)
	if _, err := create(goodsClaim(other, "goods", store.ClaimLine{ItemID: first, Quantity: 1})); err != nil {
		t.Fatalf("after a rejected claim and a goodwill refund = %v", err)
	}
}

func TestARequestIsMadeOnce(t *testing.T) {
	r := newUndoRig(t)
	o, first, _ := twoLines(r, t)
	claim := goodsClaim(o, "one", store.ClaimLine{ItemID: first, Quantity: 1})
	ids := make([]string, 8)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() {
			made, err := r.returns.CreateReturnCapped(t.Context(), claim, time.Now())
			if err != nil {
				t.Error(err)
			}
			ids[i] = made.ID
		})
	}
	wg.Wait()
	for _, id := range ids {
		if id != ids[0] {
			t.Fatalf("claims = %v", ids)
		}
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_returns WHERE order_id = $1`, o.ID); n != 1 {
		t.Fatalf("%d claims", n)
	}
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_return_lines WHERE return_id = $1`, ids[0]); n != 1 {
		t.Fatalf("%d lines", n)
	}
	if _, err := r.pool.Exec(t.Context(), `UPDATE orders SET status = 4, return_window_ends_at = now() - interval '1 hour' WHERE id = $1`, o.ID); err != nil {
		t.Fatal(err)
	}
	if made, err := r.returns.CreateReturnCapped(t.Context(), claim, time.Now()); err != nil || made.ID != ids[0] {
		t.Fatalf("a repeat after the window = %+v, %v", made, err)
	}
}

func TestAKeyStandsForItsClaim(t *testing.T) {
	r := newUndoRig(t)
	o, first, second := twoLines(r, t)
	create := func(ret store.OrderReturn) error {
		_, err := r.returns.CreateReturnCapped(t.Context(), ret, time.Now())
		return err
	}
	claim := goodsClaim(o, "key", store.ClaimLine{ItemID: first, Quantity: 1})
	if err := create(claim); err != nil {
		t.Fatal(err)
	}
	otherLine := goodsClaim(o, "key", store.ClaimLine{ItemID: second, Quantity: 1})
	otherReason := claim
	otherReason.ReasonCode = orderv1.ReturnReason_RETURN_REASON_DAMAGED
	for name, ret := range map[string]store.OrderReturn{"another line": otherLine, "another reason": otherReason, "another kind": moneyClaim(o, "key", 1000)} {
		if err := create(ret); !errors.Is(err, store.ErrRequestKeyTaken) {
			t.Errorf("%s: %v", name, err)
		}
	}
	noted := claim
	noted.Reason = "another note"
	if err := create(noted); err != nil {
		t.Errorf("another note: %v", err)
	}
}
