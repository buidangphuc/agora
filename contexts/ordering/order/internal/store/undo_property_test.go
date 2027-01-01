package store_test

import (
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestAnySeriesOfUndosKeepsTheCaps(t *testing.T) {
	r := newUndoRig(t)
	rapid.Check(t, func(rt *rapid.T) {
		ctx := t.Context()
		amount := rapid.Int64Range(0, 100000)
		paid := rapid.Bool().Draw(rt, "paid")
		total, xu, fee, voucher := 1+amount.Draw(rt, "total"), amount.Draw(rt, "xu"), amount.Draw(rt, "fee"), amount.Draw(rt, "voucher")
		o := r.order(paid, func(o *store.Order) {
			o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = total, xu, fee, voucher, voucher
		})
		value := total + xu
		filled := o
		filled.GoodsPaid, filled.ShippingPaid = 0, 0
		filled.FillPaid()
		if filled.GoodsPaid != o.GoodsPaid || filled.ShippingPaid != o.ShippingPaid {
			rt.Fatalf("FillPaid gives goods %d and shipping %d, the database %d and %d", filled.GoodsPaid, filled.ShippingPaid, o.GoodsPaid, o.ShippingPaid)
		}
		var open, refused []string
		var cancelled bool
		if !paid && rapid.Bool().Draw(rt, "completed") {
			if _, err := r.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, fromPending, "TRK-"+o.ID); err != nil {
				rt.Fatal(err)
			}
			deliver(rt, r.orders, o.ID)
			if _, err := r.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusCompleted, []store.OrderStatus{store.OrderStatusShipped}, ""); err != nil {
				rt.Fatal(err)
			}
		}
		for range rapid.IntRange(1, 10).Draw(rt, "steps") {
			switch rapid.SampledFrom([]string{"claim", "claim", "reject", "decide", "decide", "goodwill", "cancel", "hold", "confirm", "rule"}).Draw(rt, "step") {
			case "claim":
				ret, err := requestOnShipped(ctx, r.pool, r.returns, store.OrderReturn{
					OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", RefundAmount: rapid.Int64Range(1, value).Draw(rt, "claim"),
				}, 0)
				switch {
				case err == nil:
					_, err := r.returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
					if cancelled {
						if !errors.Is(err, store.ErrOrderCancelled) {
							rt.Fatalf("approve on a cancelled order = %v", err)
						}
						continue
					}
					if err != nil {
						rt.Fatal(err)
					}
					open = append(open, ret.ID)
				case errors.Is(err, store.ErrReturnExceedsRemainder), errors.Is(err, store.ErrNoReturnableRemainder), errors.Is(err, store.ErrOrderNotReturnable):
				default:
					rt.Fatal(err)
				}
			case "reject", "decide":
				if len(open) == 0 {
					continue
				}
				id := open[0]
				open = open[1:]
				var err error
				rejected := rapid.Bool().Draw(rt, "rejected")
				if rejected {
					_, err = r.returns.TransitionReturn(ctx, id, store.ReturnStatusApproved, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
				} else {
					_, err = refundReturn(ctx, r.returns, id)
				}
				if cancelled && rejected {
					if !errors.Is(err, store.ErrReturnStatusConflict) {
						rt.Fatalf("reject of a closed claim = %v", err)
					}
				} else if cancelled {
					if !errors.Is(err, store.ErrOrderCancelled) {
						rt.Fatalf("refund on a cancelled order = %v", err)
					}
				} else if err != nil {
					rt.Fatal(err)
				}
				if rejected && err == nil {
					refused = append(refused, id)
				}
			case "hold", "confirm":
				if len(refused) > 0 {
					r.dispute(rt, rapid.SampledFrom(refused).Draw(rt, "disputed"), rapid.Bool().Draw(rt, "confirmed"))
				}
			case "rule":
				if len(refused) == 0 {
					continue
				}
				id := rapid.SampledFrom(refused).Draw(rt, "ruled")
				_, _, err := r.returns.RuleReturn(ctx, r.wins(id), time.Now())
				if err != nil && !errors.Is(err, store.ErrNoReturnableRemainder) && !errors.Is(err, store.ErrRulingWaits) && !errors.Is(err, store.ErrOrderCancelled) {
					rt.Fatal(err)
				}
			case "goodwill":
				goods := rapid.Int64Range(0, o.GoodsPaid).Draw(rt, "goods")
				shipping := rapid.Int64Range(0, o.ShippingPaid).Draw(rt, "shipping")
				if goods+shipping == 0 {
					continue
				}
				_, err := r.goodwill(o.ID, uid("k"), goods, shipping)
				var left *store.GoodwillLeft
				if err != nil && !errors.As(err, &left) && !errors.Is(err, store.ErrOrderNotRefundable) && !errors.Is(err, store.ErrCancelInstead) {
					rt.Fatal(err)
				}
			case "cancel":
				err := r.cancel(o.ID)
				if err != nil && !errors.Is(err, store.ErrStatusConflict) {
					rt.Fatal(err)
				}
				cancelled = cancelled || err == nil
			}
			if got := r.undone(o.ID); got > value {
				rt.Fatalf("%d of %d are undone", got, value)
			}
		}
		rows, err := r.pool.Query(ctx, `SELECT before_value, value, (SELECT COALESCE(SUM(value), 0) FROM order_undos p WHERE p.order_id = u.order_id AND p.seq < u.seq)
			FROM order_undos u WHERE order_id = $1 ORDER BY seq`, o.ID)
		if err != nil {
			rt.Fatal(err)
		}
		defer rows.Close()
		var last int64
		for rows.Next() {
			var before, v, earlier int64
			if err := rows.Scan(&before, &v, &earlier); err != nil {
				rt.Fatal(err)
			}
			if before != earlier || before < last || before+v > value {
				rt.Fatalf("before %d, value %d after %d undone", before, v, earlier)
			}
			last = before + v
		}
		if err := rows.Err(); err != nil {
			rt.Fatal(err)
		}
	})
}

type claimWorld struct {
	in store.UndoInput
}

func (w *claimWorld) claim(ask store.ClaimAsk) (string, error) {
	c, err := store.PlanClaim(w.in, ask, time.Now())
	if err != nil {
		return "", err
	}
	c.ID = uid("claim")
	w.in.Claims = append(w.in.Claims, c)
	return c.ID, nil
}

func (w *claimWorld) decide(t *rapid.T, id string, rejected bool) store.Undo {
	claim := w.in.Claim(id)
	if rejected {
		claim.Status = store.ReturnStatusRejected
		return store.Undo{}
	}
	award := store.FullAward(w.in, *claim, orderv1.UndoActor_UNDO_ACTOR_SELLER)
	d, err := store.PlanDecision(w.in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: claim, Award: &award})
	if err != nil {
		t.Fatal(err)
	}
	claim.Status = store.ReturnStatusRefundDecided
	w.in.Order.UndoneGoods += d.Undo.Goods
	w.in.Order.UndoneShipping += d.Undo.Shipping
	w.in.Undos = append(w.in.Undos, d.Undo)
	return d.Undo
}

func drawAsk(t *rapid.T, w *claimWorld, name string, kind orderv1.ReturnKind) (store.ClaimAsk, bool) {
	ask := store.ClaimAsk{Kind: kind, Key: name, Reason: rapid.SampledFrom([]orderv1.ReturnReason{
		orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND,
	}).Draw(t, name+" reason")}
	if kind == orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY {
		ask.Reason = orderv1.ReturnReason_RETURN_REASON_DEFECTIVE
		limit := w.in.ClaimLimit()
		if limit == 0 {
			return ask, false
		}
		ask.Amount = rapid.Int64Range(1, limit).Draw(t, name+" amount")
		return ask, true
	}
	free := w.in.Free("")
	for _, i := range rapid.Permutation([]int{0, 1, 2}).Draw(t, name+" order") {
		if free[i] > 0 {
			if n := rapid.Int32Range(0, free[i]).Draw(t, name+" units"); n > 0 {
				ask.Lines = append(ask.Lines, store.ClaimLine{ItemID: w.in.Order.Items[i].ID, Quantity: n})
			}
		}
	}
	return ask, len(ask.Lines) > 0
}

func drawWorld(t *rapid.T) store.UndoInput {
	var lines []store.OrderItem
	var goods int64
	for i := range 3 {
		line := store.OrderItem{ID: string(rune('a' + i)), Quantity: rapid.Int32Range(1, 3).Draw(t, "quantity"), GoodsValue: rapid.Int64Range(1, 1000).Draw(t, "value")}
		goods += line.GoodsValue
		lines = append(lines, line)
	}
	in := claimInput(goods, rapid.Int64Range(0, 100).Draw(t, "shipping"))
	in.Order.Items = lines
	return in
}

func TestTwoOpenClaimsGiveTheSameInBothOrders(t *testing.T) {
	kinds := []orderv1.ReturnKind{orderv1.ReturnKind_RETURN_KIND_GOODS, orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY}
	rapid.Check(t, func(t *rapid.T) {
		base := claimWorld{in: drawWorld(t)}
		var ids []string
		var asks []store.ClaimAsk
		for _, name := range []string{"first", "second"} {
			ask, ok := drawAsk(t, &base, name, rapid.SampledFrom(kinds).Draw(t, name+" kind"))
			if !ok {
				return
			}
			id, err := base.claim(ask)
			if errors.Is(err, store.ErrClaimedWithoutGoods) || errors.Is(err, store.ErrNoReturnableRemainder) {
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ids, asks = append(ids, id), append(asks, ask)
		}
		rejected := []bool{rapid.Bool().Draw(t, "reject first"), rapid.Bool().Draw(t, "reject second")}
		run := func(order []int) (out [2]store.Undo) {
			w := claimWorld{in: base.in}
			w.in.Claims = append([]store.OrderReturn(nil), base.in.Claims...)
			for _, i := range order {
				out[i] = w.decide(t, ids[i], rejected[i])
			}
			if w.in.Order.UndoneGoods > w.in.Order.GoodsPaid || w.in.Order.UndoneShipping > w.in.Order.ShippingPaid {
				t.Fatalf("more than was paid is undone: %+v", w.in.Order)
			}
			return out
		}
		ab, ba := run([]int{0, 1}), run([]int{1, 0})
		var units, all int32
		for _, item := range base.in.Order.Items {
			all += item.Quantity
		}
		for _, ask := range asks {
			for _, line := range ask.Lines {
				units += line.Quantity
			}
		}
		lastUnits := units == all && len(asks[0].Lines) > 0 && len(asks[1].Lines) > 0 &&
			store.BuyersFault(asks[0].Reason) != store.BuyersFault(asks[1].Reason)
		goods, shipping := ab[0].Goods+ab[1].Goods, ab[0].Shipping+ab[1].Shipping
		if other := ba[0].Goods + ba[1].Goods; goods != other {
			t.Fatalf("%d goods one way, %d the other", goods, other)
		}
		if other := ba[0].Shipping + ba[1].Shipping; !lastUnits && shipping != other {
			t.Fatalf("%d shipping one way, %d the other", shipping, other)
		}
	})
}

func lineTaking(in store.UndoInput, itemID string) (taken, held, quantity int32) {
	for _, item := range in.Order.Items {
		if item.ID == itemID {
			quantity = item.Quantity
		}
	}
	for _, u := range in.Undos {
		for _, line := range u.Lines {
			if line.ItemID == itemID {
				taken += line.Quantity
			}
		}
	}
	for _, c := range in.Claims {
		for _, line := range c.Lines {
			if line.ItemID != itemID {
				continue
			}
			switch {
			case c.Status == store.ReturnStatusPending || c.Status == store.ReturnStatusApproved:
				taken += line.Quantity
			case c.Status == store.ReturnStatusRejected && c.Holds.Open() != nil:
				held += line.Quantity
			}
		}
	}
	return taken, held, quantity
}

func (w *claimWorld) hold(t *rapid.T, id string) {
	claim := w.in.Claim(id)
	if claim.Holds.Open() != nil {
		return
	}
	now := time.Now()
	w.in.Order.Status, claim.StatusChangedAt = store.OrderStatusShipped, now
	hw, _, err := store.PlanHold(w.in, store.HoldAsk{ReturnID: id, OrderID: claim.OrderID, BuyerID: claim.BuyerID, DisputeID: uid("d")}, nil, now)
	if errors.Is(err, store.ErrDisputeNotAllowed) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	claim.Holds = hw.Apply(claim.Holds)
}

func (w *claimWorld) part(t *rapid.T, id string) bool {
	claim := w.in.Claim(id)
	disputeID, now := uid("d"), time.Now()
	if open := claim.Holds.Open(); open != nil {
		disputeID = open.DisputeID
	}
	plan, err := store.PlanDisputeRuling(w.in, store.Ruling{
		DisputeNews: store.DisputeNews{DisputeID: disputeID, OrderID: claim.OrderID, ReturnID: id, Version: 1, At: now},
		End:         store.HoldRuledForBuyer, Award: rapid.Int64Range(1, 3100).Draw(t, "award"),
	}, now)
	if errors.Is(err, store.ErrRulingWaits) {
		return false
	}
	if err != nil {
		t.Fatal(err)
	}
	if plan.Refund == nil {
		return false
	}
	d, err := store.PlanDecision(w.in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_DISPUTE, Return: claim, Award: &plan.Refund.Award})
	if err != nil {
		t.Fatal(err)
	}
	claim.Status, claim.Holds = store.ReturnStatusRefundDecided, nil
	w.in.Order.UndoneGoods += d.Undo.Goods
	w.in.Order.UndoneShipping += d.Undo.Shipping
	w.in.Undos = append(w.in.Undos, d.Undo)
	return true
}

func TestUnitsNeverPassTheLine(t *testing.T) {
	kinds := []orderv1.ReturnKind{orderv1.ReturnKind_RETURN_KIND_GOODS, orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY}
	rapid.Check(t, func(t *rapid.T) {
		w := claimWorld{in: drawWorld(t)}
		var open, rejected []string
		for range rapid.IntRange(1, 12).Draw(t, "steps") {
			switch step := rapid.SampledFrom([]string{"claim", "claim", "decide", "reject", "rule", "hold", "part"}).Draw(t, "step"); {
			case step == "claim":
				ask, ok := drawAsk(t, &w, uid("ask"), rapid.SampledFrom(kinds).Draw(t, "kind"))
				if !ok {
					continue
				}
				id, err := w.claim(ask)
				if errors.Is(err, store.ErrClaimedWithoutGoods) || errors.Is(err, store.ErrNoReturnableRemainder) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				open = append(open, id)
				for _, line := range w.in.Claim(id).Lines {
					if taken, held, quantity := lineTaking(w.in, line.ItemID); taken+held > quantity {
						t.Fatalf("a claim took a held unit: %d taken and %d held of %d", taken, held, quantity)
					}
				}
			case step == "hold" && len(rejected) > 0:
				w.hold(t, rapid.SampledFrom(rejected).Draw(t, "held"))
			case step == "part" && len(rejected) > 0:
				i := rapid.IntRange(0, len(rejected)-1).Draw(t, "ruled")
				if w.part(t, rejected[i]) {
					rejected = append(rejected[:i], rejected[i+1:]...)
				}
			case step == "rule" && len(rejected) > 0:
				claim := w.in.Claim(rejected[0])
				rejected = rejected[1:]
				award, err := store.PlanRuling(w.in, *claim)
				if errors.Is(err, store.ErrNoReturnableRemainder) || errors.Is(err, store.ErrRulingWaits) {
					continue
				}
				if err != nil {
					t.Fatal(err)
				}
				d, err := store.PlanDecision(w.in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_DISPUTE, Return: claim, Award: &award})
				if err != nil {
					t.Fatal(err)
				}
				claim.Status, claim.Holds = store.ReturnStatusRefundDecided, nil
				w.in.Order.UndoneGoods += d.Undo.Goods
				w.in.Order.UndoneShipping += d.Undo.Shipping
				w.in.Undos = append(w.in.Undos, d.Undo)
			case (step == "decide" || step == "reject") && len(open) > 0:
				id := open[0]
				open = open[1:]
				w.decide(t, id, step == "reject")
				if step == "reject" {
					rejected = append(rejected, id)
				}
			}
			for i, item := range w.in.Order.Items {
				if taken, _, quantity := lineTaking(w.in, item.ID); taken > quantity {
					t.Fatalf("%d units of line %d are taken, it has %d", taken, i, quantity)
				}
			}
			if w.in.Order.UndoneGoods > w.in.Order.GoodsPaid || w.in.Order.UndoneShipping > w.in.Order.ShippingPaid {
				t.Fatalf("more than was paid is undone: %+v", w.in.Order)
			}
		}
	})
}

func TestOpenReturnsOfOneLineGiveItsValue(t *testing.T) {
	const value = int64(100000)
	base := claimInput(value, 0, value)
	base.Order.Items[0].Quantity = 3
	w := claimWorld{in: base}
	var ids []string
	for range 3 {
		id, err := w.claim(store.ClaimAsk{
			Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, Reason: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
			Lines: []store.ClaimLine{{ItemID: "a", Quantity: 1}},
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if left := w.in.ClaimLimit(); left != 0 {
		t.Fatalf("%d left for a claim without goods", left)
	}
	if _, _, err := store.PlanGoodwill(w.in, orderv1.UndoActor_UNDO_ACTOR_SELLER, store.Goodwill{Goods: 1}, time.Now()); !errors.Is(err, store.ErrRefundAboveRest) {
		t.Fatalf("goodwill = %v", err)
	}
	rapid.Check(t, func(rt *rapid.T) {
		run := claimWorld{in: w.in}
		run.in.Claims = append([]store.OrderReturn(nil), w.in.Claims...)
		var sum int64
		for _, id := range rapid.Permutation(ids).Draw(rt, "order") {
			sum += run.decide(rt, id, false).Goods
		}
		if sum != value {
			rt.Fatalf("the units give %d of %d", sum, value)
		}
	})
}

func (r *undoRig) dispute(t *rapid.T, id string, confirm bool) {
	ctx := r.t.Context()
	ret, err := r.returns.GetReturn(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	disputeID, now := uid("d"), time.Now()
	_, err = r.returns.OpenDisputeHold(ctx, store.HoldAsk{ReturnID: id, OrderID: ret.OrderID, DisputeID: disputeID, BuyerID: ret.BuyerID}, now)
	if errors.Is(err, store.ErrDisputeNotAllowed) || errors.Is(err, store.ErrDisputeOpen) {
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if confirm {
		news := store.DisputeNews{DisputeID: disputeID, OrderID: ret.OrderID, ReturnID: id, Version: 1, At: now}
		if err := r.returns.ConfirmDispute(ctx, news, now); err != nil {
			t.Fatal(err)
		}
	}
}
