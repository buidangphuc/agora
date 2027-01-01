package store_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestAUnitCannotBeReturnedTwice(t *testing.T) {
	const unit = int64(100000)
	for name, askers := range map[string]int{"one after the other": 2, "eight at once": 8} {
		t.Run(name, func(t *testing.T) {
			r := newUndoRig(t)
			r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool),
				store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow))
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
					continue
				}
				var taken *store.UnitsTaken
				if !errors.Is(err, store.ErrReturnUnitsTaken) || !errors.As(err, &taken) || taken.Left != 0 {
					t.Errorf("a loser got %v, want the units taken with 0 left", err)
				}
			}
			if accepted != 1 {
				t.Errorf("claims of the one unit accepted = %d, want 1", accepted)
			}
			if n := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_type LIKE '%ReturnChanged'`); n != 1 {
				t.Errorf("%d ReturnChanged rows, want 1", n)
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

func workedLines(in *store.Order) {
	in.DiscountAmount = 80000
	in.Items = []store.OrderItem{
		{ListingID: "shirts", Quantity: 3, UnitPrice: 99000},
		{ListingID: "bundled", Quantity: 1, UnitPrice: 180000},
	}
}

func units(quantity int32, price, shipping int64) func(*store.Order) {
	return func(in *store.Order) {
		in.TotalAmount, in.XuAmount, in.ShippingFee = int64(quantity)*price+shipping, 0, shipping
		in.DiscountAmount, in.PlatformDiscountAmount = 0, 0
		in.Items = []store.OrderItem{{ListingID: "same", Quantity: quantity, UnitPrice: price}}
	}
}

func (r *undoRig) delivered(change ...func(*store.Order)) store.Order {
	r.t.Helper()
	o := r.ship(r.order(true, change...))
	deliver(r.t, r.orders, o.ID)
	return r.reread(o)
}

func (r *undoRig) reread(o store.Order) store.Order {
	r.t.Helper()
	o, err := r.orders.GetOrder(r.t.Context(), o.ID)
	if err != nil {
		r.t.Fatal(err)
	}
	return o
}

func unitsOf(o store.Order, item int, n int32) store.ClaimLine {
	return store.ClaimLine{ItemID: o.Items[item].ID, Quantity: n}
}

func changedMind(c store.OrderReturn) store.OrderReturn {
	c.ReasonCode = orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND
	return c
}

func (r *undoRig) create(c store.OrderReturn) (store.OrderReturn, error) {
	return r.returns.CreateReturnCapped(r.t.Context(), c, time.Now())
}

func (r *undoRig) ask(c store.OrderReturn) store.OrderReturn {
	r.t.Helper()
	made, err := r.create(c)
	if err != nil {
		r.t.Fatal(err)
	}
	return made
}

func (r *undoRig) move(id string, to store.ReturnStatus) {
	r.t.Helper()
	if _, err := r.returns.TransitionReturn(r.t.Context(), id, store.ReturnStatusPending, to, bySeller); err != nil {
		r.t.Fatal(err)
	}
}

func (r *undoRig) settle(id string) store.Undo {
	r.t.Helper()
	r.move(id, store.ReturnStatusApproved)
	return r.decide(id)
}

func (r *undoRig) wantParts(u store.Undo, goods, shipping int64) {
	r.t.Helper()
	if u.Goods != goods || u.Shipping != shipping {
		r.t.Fatalf("the undo gives %d goods and %d shipping, want %d and %d", u.Goods, u.Shipping, goods, shipping)
	}
}

func wantRefused(t *testing.T, err, want error) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestAClaimThatFindsNothingStillEnds(t *testing.T) {
	r := newUndoRig(t)
	o := r.delivered(workedLines)
	r.mustGoodwill(o.ID, uid("g"), 100000, 0)
	one := r.ask(changedMind(goodsClaim(o, "one", unitsOf(o, 0, 1))))
	rest := r.ask(changedMind(goodsClaim(o, "rest", unitsOf(o, 0, 2), unitsOf(o, 1, 1))))
	r.move(one.ID, store.ReturnStatusApproved)
	r.move(rest.ID, store.ReturnStatusApproved)
	r.wantParts(r.decide(rest.ID), 297000, 0)
	got, err := refundReturn(t.Context(), r.returns, one.ID)
	if err != nil {
		t.Fatal(err)
	}
	u := got.Undo
	if got.Status != store.ReturnStatusRefundDecided || u.Value != 0 || u.Asked != 82396 ||
		u.MoneyState != orderv1.UndoMoneyState_UNDO_MONEY_STATE_NOTHING_TO_SEND {
		t.Fatalf("return %v, undo = %+v", got.Status, u)
	}
}

func TestAFeeThatIsGoneStillCountsAsAsked(t *testing.T) {
	r := newUndoRig(t)
	o := r.delivered(vouchersPaidGoods, func(in *store.Order) {
		in.Items = []store.OrderItem{{ListingID: "L", Quantity: 2, UnitPrice: 50000}}
	})
	first := r.ask(goodsClaim(o, "a", unitsOf(o, 0, 1)))
	second := r.ask(goodsClaim(o, "b", unitsOf(o, 0, 1)))
	r.settle(first.ID)
	r.move(second.ID, store.ReturnStatusApproved)
	r.mustGoodwill(o.ID, uid("g"), 0, 30000)
	if u := r.decide(second.ID); u.Value != 0 || u.Asked != 30000 {
		t.Fatalf("undo = %+v", u)
	}
}

func TestAReturnAndAClaimWithoutGoodsAtOnce(t *testing.T) {
	r := newUndoRig(t)
	for range 10 {
		o := r.delivered(workedLines)
		asks := []store.OrderReturn{goodsClaim(o, "goods", unitsOf(o, 0, 1)), moneyClaim(o, "money", 397000)}
		errs := make([]error, len(asks))
		var wg sync.WaitGroup
		for i := range asks {
			wg.Go(func() { _, errs[i] = r.create(asks[i]) })
		}
		wg.Wait()
		switch {
		case errs[0] == nil && errors.Is(errs[1], store.ErrReturnExceedsRemainder):
		case errs[1] == nil && errors.Is(errs[0], store.ErrClaimedWithoutGoods):
		default:
			t.Fatalf("return = %v, claim without goods = %v", errs[0], errs[1])
		}
	}
	for _, goodsFirst := range []bool{true, false} {
		o := r.delivered(workedLines)
		goods := r.ask(goodsClaim(o, "goods", unitsOf(o, 0, 1)))
		money := r.ask(moneyClaim(o, "money", 314604))
		ids := []string{goods.ID, money.ID}
		if !goodsFirst {
			slices.Reverse(ids)
		}
		a, b := r.settle(ids[0]), r.settle(ids[1])
		if a.Goods+b.Goods != 397000 || a.Shipping+b.Shipping != 0 {
			t.Fatalf("goods first %v: %+v and %+v", goodsFirst, a, b)
		}
	}
}

func TestGoodsThatVouchersPaidCanComeBack(t *testing.T) {
	r := newUndoRig(t)
	o := r.delivered(vouchersPaidGoods, func(in *store.Order) {
		in.Items = []store.OrderItem{{ListingID: "L", Quantity: 2, UnitPrice: 50000}}
	})
	var undos []store.Undo
	for _, key := range []string{"one", "two"} {
		claim := r.ask(changedMind(goodsClaim(o, key, unitsOf(o, 0, 1))))
		if claim.RefundAmount != 0 {
			t.Fatalf("value %d", claim.RefundAmount)
		}
		undos = append(undos, r.settle(claim.ID))
	}
	if undos[1].Voucher != 100000 || undos[1].Shipping != 0 {
		t.Fatalf("second undo = %+v", undos[1])
	}
	for _, u := range undos {
		if u.StockState != orderv1.UndoStockState_UNDO_STOCK_STATE_WAITING_SELLER {
			t.Fatalf("stock state %v", u.StockState)
		}
	}
}

func TestTheGoodsAreRefundedAndTheFeeIsNot(t *testing.T) {
	r := newUndoRig(t)
	o := r.delivered(units(1, 100000, 30000))
	r.mustGoodwill(o.ID, uid("g"), 100000, 0)
	_, err := r.create(changedMind(goodsClaim(o, "mind", unitsOf(o, 0, 1))))
	wantRefused(t, err, store.ErrNoReturnableRemainder)
	claim := r.ask(goodsClaim(o, "broken", unitsOf(o, 0, 1)))
	if claim.GoodsAmount != 0 || claim.ShippingAmount != 30000 {
		t.Fatalf("claim = %+v", claim)
	}
}

func TestTheOrderOfDecisionsDoesNotChangeTheSum(t *testing.T) {
	r := newUndoRig(t)
	cases := []struct {
		goodwill, goods, shipping int64
		claims                    func(store.Order) []store.OrderReturn
	}{
		{0, 397000, 0, func(o store.Order) []store.OrderReturn {
			return []store.OrderReturn{goodsClaim(o, "a", unitsOf(o, 0, 1)), moneyClaim(o, "b", 314604)}
		}},
		{20000, 377000, 32000, func(o store.Order) []store.OrderReturn {
			return []store.OrderReturn{goodsClaim(o, "a", unitsOf(o, 0, 1)), goodsClaim(o, "b", unitsOf(o, 0, 2), unitsOf(o, 1, 1))}
		}},
	}
	for _, c := range cases {
		run := func(firstDecided, rejected int, rejectedFirst bool) (goods, shipping int64) {
			o := r.delivered(workedLines)
			if c.goodwill > 0 {
				r.mustGoodwill(o.ID, uid("g"), c.goodwill, 0)
			}
			var ids []string
			for _, claim := range c.claims(o) {
				ids = append(ids, r.ask(claim).ID)
			}
			order := []int{firstDecided, 1 - firstDecided}
			if rejected >= 0 {
				order = []int{1 - rejected}
				if rejectedFirst {
					r.move(ids[rejected], store.ReturnStatusRejected)
				}
			}
			for _, i := range order {
				u := r.settle(ids[i])
				goods, shipping = goods+u.Goods, shipping+u.Shipping
			}
			if rejected >= 0 && !rejectedFirst {
				r.move(ids[rejected], store.ReturnStatusRejected)
			}
			return goods, shipping
		}
		for _, first := range []int{0, 1} {
			if goods, shipping := run(first, -1, false); goods != c.goods || shipping != c.shipping {
				t.Fatalf("claim %d first: %d goods and %d shipping, want %d and %d", first, goods, shipping, c.goods, c.shipping)
			}
		}
		for _, rejected := range []int{0, 1} {
			beforeGoods, beforeShipping := run(0, rejected, true)
			afterGoods, afterShipping := run(0, rejected, false)
			if beforeGoods != afterGoods || beforeShipping != afterShipping {
				t.Fatalf("rejecting claim %d: %d and %d before, %d and %d after", rejected, beforeGoods, beforeShipping, afterGoods, afterShipping)
			}
		}
	}
}

func TestTheLastReturnDecidesAboutTheFee(t *testing.T) {
	r := newUndoRig(t)
	for _, faultLast := range []bool{true, false} {
		o := r.delivered(workedLines)
		fault := r.ask(goodsClaim(o, "fault", unitsOf(o, 0, 3)))
		mind := r.ask(changedMind(goodsClaim(o, "mind", unitsOf(o, 1, 1))))
		ids, shipping := []string{mind.ID, fault.ID}, int64(32000)
		if !faultLast {
			ids, shipping = []string{fault.ID, mind.ID}, 0
		}
		a, b := r.settle(ids[0]), r.settle(ids[1])
		if a.Goods+b.Goods != 397000 || a.Shipping != 0 || b.Shipping != shipping {
			t.Fatalf("fault last %v: %+v and %+v", faultLast, a, b)
		}
	}
}

func TestARejectedClaimFreesItsUnits(t *testing.T) {
	r := newUndoRig(t)
	o := r.delivered(units(2, linePrice, 0))
	first := r.ask(goodsClaim(o, "a", unitsOf(o, 0, 2)))
	r.move(first.ID, store.ReturnStatusRejected)
	r.ask(goodsClaim(o, "b", unitsOf(o, 0, 2)))
	_, err := r.create(goodsClaim(o, "c", unitsOf(o, 0, 1)))
	wantRefused(t, err, store.ErrReturnUnitsTaken)
}

func TestAChangeOfMindPaysForTheDelivery(t *testing.T) {
	r := newUndoRig(t)
	mind := r.delivered(workedLines)
	r.wantParts(r.settle(r.ask(changedMind(goodsClaim(mind, "all", unitsOf(mind, 0, 3), unitsOf(mind, 1, 1)))).ID), 397000, 0)
	_, err := r.create(moneyClaim(mind, "fee", 32000))
	wantRefused(t, err, store.ErrNoReturnableRemainder)

	fault := r.delivered(workedLines)
	r.wantParts(r.settle(r.ask(goodsClaim(fault, "all", unitsOf(fault, 0, 3), unitsOf(fault, 1, 1))).ID), 397000, 32000)

	both := r.delivered(workedLines)
	r.wantParts(r.settle(r.ask(goodsClaim(both, "line", unitsOf(both, 0, 3))).ID), 247188, 0)
	r.wantParts(r.settle(r.ask(changedMind(goodsClaim(both, "rest", unitsOf(both, 1, 1)))).ID), 149812, 0)
}

func TestTheShippingFollowsTheLastUnit(t *testing.T) {
	r := newUndoRig(t)
	for _, reversed := range []bool{false, true} {
		o := r.delivered(units(2, linePrice, 30000))
		ids := []string{r.ask(goodsClaim(o, "a", unitsOf(o, 0, 1))).ID, r.ask(goodsClaim(o, "b", unitsOf(o, 0, 1))).ID}
		if reversed {
			slices.Reverse(ids)
		}
		r.wantParts(r.settle(ids[0]), linePrice, 0)
		r.wantParts(r.settle(ids[1]), linePrice, 30000)
	}
}

func TestAMissingAndABrokenUnit(t *testing.T) {
	r := newUndoRig(t)
	missing := func(o store.Order, key string) store.OrderReturn {
		c := moneyClaim(o, key, linePrice)
		c.ReasonCode = orderv1.ReturnReason_RETURN_REASON_NOT_RECEIVED
		return c
	}
	o := r.delivered(units(2, linePrice, 30000))
	broken := r.ask(goodsClaim(o, "broken", unitsOf(o, 0, 1)))
	_, err := r.create(moneyClaim(o, "more", linePrice+1))
	wantRefused(t, err, store.ErrReturnExceedsRemainder)
	money := r.ask(missing(o, "missing"))
	a, b := r.settle(broken.ID), r.settle(money.ID)
	if a.Goods+b.Goods != 2*linePrice || a.Shipping+b.Shipping != 0 {
		t.Fatalf("%+v and %+v", a, b)
	}

	other := r.delivered(units(2, linePrice, 30000))
	r.ask(missing(other, "missing"))
	_, err = r.create(goodsClaim(other, "broken", unitsOf(other, 0, 1)))
	wantRefused(t, err, store.ErrClaimedWithoutGoods)
	r.ask(moneyClaim(other, "second", linePrice))
}

func TestAClaimWithoutGoodsNeverGivesTheFee(t *testing.T) {
	r := newUndoRig(t)
	for _, reason := range []orderv1.ReturnReason{
		orderv1.ReturnReason_RETURN_REASON_NOT_RECEIVED, orderv1.ReturnReason_RETURN_REASON_DAMAGED,
		orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM,
		orderv1.ReturnReason_RETURN_REASON_OTHER,
	} {
		o := r.delivered(workedLines)
		claim := func(key string, amount int64) store.OrderReturn {
			c := moneyClaim(o, key, amount)
			c.ReasonCode = reason
			return c
		}
		_, err := r.create(claim("over", 397001))
		wantRefused(t, err, store.ErrReturnExceedsRemainder)
		r.wantParts(r.settle(r.ask(claim("all", 397000)).ID), 397000, 0)
		_, err = r.create(claim("fee", 32000))
		wantRefused(t, err, store.ErrNoReturnableRemainder)
		r.mustGoodwill(o.ID, uid("g"), 0, 32000)
	}
}
