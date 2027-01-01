package store_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type quoted struct {
	value, goods, shipping, money, xu, voucher int64
	channel                                    orderv1.UndoChannel
}

func quoteOf(u store.Undo) quoted {
	return quoted{u.Value, u.Goods, u.Shipping, u.Money, u.Xu, u.Voucher, u.Channel}
}

func sameRefusal(rt *rapid.T, step string, quote, call error) bool {
	for _, sentinel := range []error{
		store.ErrReturnExceedsRemainder, store.ErrNoReturnableRemainder, store.ErrOrderNotReturnable, store.ErrOrderNotDelivered,
		store.ErrReturnWindowClosed, store.ErrOrderNotRefundable, store.ErrCancelInstead, store.ErrRefundAboveRest,
		store.ErrClaimedWithoutGoods, store.ErrReturnUnitsTaken,
	} {
		if errors.Is(quote, sentinel) != errors.Is(call, sentinel) {
			rt.Fatalf("%s: quote = %v, call = %v", step, quote, call)
		}
	}
	if (quote == nil) != (call == nil) {
		rt.Fatalf("%s: quote = %v, call = %v", step, quote, call)
	}
	return quote != nil
}

func drawClaim(rt *rapid.T, in store.UndoInput, value int64) store.ClaimAsk {
	if rapid.Bool().Draw(rt, "without goods") {
		return store.ClaimAsk{
			Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY,
			Reason: rapid.SampledFrom([]orderv1.ReturnReason{
				orderv1.ReturnReason_RETURN_REASON_NOT_RECEIVED, orderv1.ReturnReason_RETURN_REASON_DAMAGED,
				orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM,
				orderv1.ReturnReason_RETURN_REASON_OTHER,
			}).Draw(rt, "reason"),
			Amount: rapid.Int64Range(1, value).Draw(rt, "claim"),
		}
	}
	ask := store.ClaimAsk{
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS,
		Reason: rapid.SampledFrom([]orderv1.ReturnReason{
			orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND, orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
			orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM, orderv1.ReturnReason_RETURN_REASON_DAMAGED,
			orderv1.ReturnReason_RETURN_REASON_OTHER,
		}).Draw(rt, "reason"),
	}
	for _, item := range in.Order.Items {
		if n := rapid.Int32Range(0, item.Quantity).Draw(rt, "units"); n > 0 {
			ask.Lines = append(ask.Lines, store.ClaimLine{ItemID: item.ID, Quantity: n})
		}
	}
	if len(ask.Lines) == 0 {
		ask.Lines = []store.ClaimLine{{ItemID: in.Order.Items[0].ID, Quantity: 1}}
	}
	return ask
}

func TestTheDecisionGivesWhatTheQuoteSaid(t *testing.T) {
	r := newUndoRig(t)
	rapid.Check(t, func(rt *rapid.T) {
		ctx := t.Context()
		amount := rapid.Int64Range(0, 100000)
		paid := rapid.Bool().Draw(rt, "paid")
		total, xu, fee, voucher := 1+amount.Draw(rt, "total"), amount.Draw(rt, "xu"), amount.Draw(rt, "fee"), amount.Draw(rt, "voucher")
		var items []store.OrderItem
		for _, listing := range []string{"l1", "l2"} {
			items = append(items, store.OrderItem{
				ListingID: listing, Quantity: rapid.Int32Range(1, 3).Draw(rt, "quantity"), UnitPrice: 1 + amount.Draw(rt, "price"),
			})
		}
		o := r.order(paid, func(o *store.Order) {
			o.Items = items
			o.TotalAmount, o.XuAmount, o.ShippingFee, o.DiscountAmount, o.PlatformDiscountAmount = total, xu, fee, voucher, voucher
		})
		if rapid.Bool().Draw(rt, "delivered") {
			if _, err := r.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusShipped, fromPendingPaid, "TRK-"+o.ID); err != nil {
				rt.Fatal(err)
			}
			deliver(rt, r.orders, o.ID)
		}
		read := func() store.UndoInput {
			in, err := r.orders.ReadUndoInput(ctx, o.ID)
			if err != nil {
				rt.Fatal(err)
			}
			return in
		}
		value := total + xu
		var approved, rejected []string
		for range rapid.IntRange(1, 8).Draw(rt, "steps") {
			switch rapid.SampledFrom([]string{"claim", "claim", "decide", "reject", "rule", "goodwill", "cancel", "hold"}).Draw(rt, "step") {
			case "claim":
				ask := drawClaim(rt, read(), value)
				claim, quoteErr := store.PlanClaim(read(), ask, time.Now())
				made, callErr := r.returns.CreateReturnCapped(ctx, store.OrderReturn{
					OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Status: store.ReturnStatusPending,
					Kind: ask.Kind, ReasonCode: ask.Reason, Lines: ask.Lines, RefundAmount: ask.Amount, RequestKey: uid("q"),
				}, time.Now())
				if sameRefusal(rt, "claim", quoteErr, callErr) {
					continue
				}
				if claim.RefundAmount != made.RefundAmount || claim.GoodsAmount != made.GoodsAmount || claim.ShippingAmount != made.ShippingAmount ||
					!slices.Equal(claim.Lines, made.Lines) {
					rt.Fatalf("claim quoted %+v, made %+v", claim, made)
				}
				in := read()
				stored := in.Claim(made.ID)
				award := store.FullAward(in, *stored, orderv1.UndoActor_UNDO_ACTOR_SELLER)
				next, err := store.PlanDecision(in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: stored, Award: &award})
				if err != nil {
					rt.Fatal(err)
				}
				otherReturn := slices.ContainsFunc(in.Claims, func(c store.OrderReturn) bool {
					return c.ID != made.ID && c.Kind == orderv1.ReturnKind_RETURN_KIND_GOODS &&
						(c.Status == store.ReturnStatusPending || c.Status == store.ReturnStatusApproved)
				})
				if next.Undo.Goods < made.GoodsAmount || next.Undo.Goods > made.GoodsAmount && !otherReturn {
					rt.Fatalf("a decision right after the request gives %d goods, quoted %d", next.Undo.Goods, made.GoodsAmount)
				}
				if _, err := r.returns.TransitionReturn(ctx, made.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller); err != nil {
					rt.Fatal(err)
				}
				approved = append(approved, made.ID)
			case "decide":
				if len(approved) == 0 {
					continue
				}
				id := approved[0]
				approved = approved[1:]
				in := read()
				claim := in.Claim(id)
				if claim.Status != store.ReturnStatusApproved {
					continue
				}
				award := store.FullAward(in, *claim, orderv1.UndoActor_UNDO_ACTOR_SELLER)
				plan, quoteErr := store.PlanDecision(in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: claim, Award: &award})
				got, callErr := refundReturn(ctx, r.returns, id)
				if sameRefusal(rt, "decide", quoteErr, callErr) {
					continue
				}
				if quoteOf(plan.Undo) != quoteOf(*got.Undo) {
					rt.Fatalf("decision quoted %+v, made %+v", plan.Undo, got.Undo)
				}
			case "reject":
				if len(approved) == 0 {
					continue
				}
				id := approved[0]
				approved = approved[1:]
				if claim := read().Claim(id); claim.Status != store.ReturnStatusApproved {
					continue
				}
				if _, err := r.returns.TransitionReturn(ctx, id, store.ReturnStatusApproved, store.ReturnStatusRejected, bySeller); err != nil {
					rt.Fatal(err)
				}
				rejected = append(rejected, id)
			case "hold":
				if len(rejected) > 0 {
					r.dispute(rt, rapid.SampledFrom(rejected).Draw(rt, "disputed"), rapid.Bool().Draw(rt, "confirmed"))
				}
			case "rule":
				if len(rejected) == 0 {
					continue
				}
				id := rejected[0]
				rejected = rejected[1:]
				if _, _, err := r.returns.RuleReturn(ctx, r.wins(id), time.Now()); err != nil && !errors.Is(err, store.ErrNoReturnableRemainder) && !errors.Is(err, store.ErrRulingWaits) && !errors.Is(err, store.ErrOrderCancelled) {
					rt.Fatal(err)
				}
			case "goodwill":
				g := store.Goodwill{
					RefundID: uid("k"), Goods: rapid.Int64Range(0, o.GoodsPaid).Draw(rt, "goods"),
					Shipping: rapid.Int64Range(0, o.ShippingPaid).Draw(rt, "shipping"), Note: "n",
				}
				if g.Goods+g.Shipping == 0 {
					continue
				}
				plan, _, quoteErr := store.PlanGoodwill(read(), orderv1.UndoActor_UNDO_ACTOR_STAFF, g, time.Now())
				got, callErr := r.returns.RefundGoodwill(ctx, o.ID, byStaff, g, time.Now())
				if sameRefusal(rt, "goodwill", quoteErr, callErr) {
					continue
				}
				if quoteOf(plan.Undo) != quoteOf(got) {
					rt.Fatalf("goodwill quoted %+v, made %+v", plan.Undo, got)
				}
			case "cancel":
				in := read()
				if in.Order.Status != store.OrderStatusPending && in.Order.Status != store.OrderStatusPaid {
					continue
				}
				plan, quoteErr := store.PlanDecision(in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_BUYER})
				cancelled, callErr := r.orders.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusCancelled, fromPendingPaid, "")
				if sameRefusal(rt, "cancel", quoteErr, callErr) {
					continue
				}
				if quoteOf(plan.Undo) != quoteOf(*cancelled.CancelUndo) {
					rt.Fatalf("cancel quoted %+v, made %+v", plan.Undo, cancelled.CancelUndo)
				}
				approved = nil
			}
		}
	})
}
