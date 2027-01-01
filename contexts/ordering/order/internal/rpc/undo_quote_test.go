package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func quoteNew(orderID string, amount int64) *orderv1.QuoteUndoRequest {
	return &orderv1.QuoteUndoRequest{OrderId: orderID, Ask: &orderv1.QuoteUndoRequest_NewReturn{NewReturn: &orderv1.QuoteNewReturn{
		Amount: amount, Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DAMAGED,
	}}}
}

func quoteAll(o store.Order) *orderv1.QuoteUndoRequest {
	ask := &orderv1.QuoteNewReturn{Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE}
	for _, item := range o.Items {
		ask.Lines = append(ask.Lines, &orderv1.OrderItemUnits{OrderItemId: item.ID, Quantity: item.Quantity})
	}
	return &orderv1.QuoteUndoRequest{OrderId: o.ID, Ask: &orderv1.QuoteUndoRequest_NewReturn{NewReturn: ask}}
}

func quoteReturn(orderID, returnID string) *orderv1.QuoteUndoRequest {
	return &orderv1.QuoteUndoRequest{OrderId: orderID, Ask: &orderv1.QuoteUndoRequest_ReturnId{ReturnId: returnID}}
}

func quoteGoodwill(orderID string, goods, shipping int64) *orderv1.QuoteUndoRequest {
	return &orderv1.QuoteUndoRequest{OrderId: orderID, Ask: &orderv1.QuoteUndoRequest_Goodwill{
		Goodwill: &orderv1.QuoteGoodwill{GoodsAmount: goods, ShippingAmount: shipping},
	}}
}

func quoteCancel(orderID string) *orderv1.QuoteUndoRequest {
	return &orderv1.QuoteUndoRequest{OrderId: orderID, Ask: &orderv1.QuoteUndoRequest_Cancel{Cancel: &orderv1.QuoteCancel{}}}
}

func TestTheBuyerSeesMoneyAndXuBeforeAsking(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, true)
	got, err := e.h.QuoteUndo(buyerCtxForRMA(), quoteAll(o))
	if err != nil {
		t.Fatal(err)
	}
	if got.GetAskedValue() != 429000 || got.GetMoney() != 392000 || got.GetXu() != 37000 || got.GetPlatformVoucher() != 0 ||
		got.GetGoodsValue()+got.GetShippingValue() != 429000 || got.GetChannel() != orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER ||
		got.GetGoodsLeft() != o.GoodsPaid || got.GetShippingLeft() != o.ShippingPaid {
		t.Fatalf("quote = %v", got)
	}
	if n := e.count(t, `SELECT count(*) FROM order_returns WHERE order_id = $1`, o.ID); n != 0 {
		t.Fatalf("a quote wrote %d claims", n)
	}
	part, err := e.h.QuoteUndo(buyerCtxForRMA(), quoteNew(o.ID, 82396))
	if err != nil || part.GetMoney() != 75290 || part.GetXu() != 7106 {
		t.Fatalf("a part = %v, %v", part, err)
	}
	other := e.delivered(t, true)
	if _, err := e.returns.RefundGoodwill(t.Context(), other.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF},
		store.Goodwill{RefundID: "g0", Goods: 20000, Note: "n"}, now()); err != nil {
		t.Fatal(err)
	}
	rest, err := e.h.QuoteUndo(buyerCtxForRMA(), quoteAll(other))
	if err != nil || rest.GetAskedValue() != 429000 || rest.GetGoodsValue()+rest.GetShippingValue() != 409000 {
		t.Fatalf("what is left = %v, %v", rest, err)
	}
	_, err = e.h.QuoteUndo(buyerCtxForRMA(), quoteNew(o.ID, 500000))
	wantReason(t, err, codes.InvalidArgument, "REFUND_AMOUNT_INVALID")

	seller, err := e.h.QuoteUndo(rmaSeller(), quoteGoodwill(o.ID, 0, 0))
	if err != nil || seller.GetMoney() != 0 || seller.GetGoodsLeft() != o.GoodsPaid || seller.GetShippingLeft() != o.ShippingPaid {
		t.Fatalf("what is left = %v, %v", seller, err)
	}
}

func TestACancelAfterAGoodwillRefundNamesTheRest(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.placed(t, true)
	if _, err := e.returns.RefundGoodwill(t.Context(), o.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF},
		store.Goodwill{RefundID: "g1", Goods: 20000, Note: "n"}, now()); err != nil {
		t.Fatal(err)
	}
	got, err := e.h.QuoteUndo(buyerCtxForRMA(), quoteCancel(o.ID))
	if err != nil {
		t.Fatal(err)
	}
	if got.GetMoney() != 373724 || got.GetXu() != 35276 || got.GetGoodsLeft() != o.GoodsPaid-20000 {
		t.Fatalf("quote = %v", got)
	}
	unpaid, err := e.h.QuoteUndo(buyerCtxForRMA(), quoteCancel(e.placed(t, false).ID))
	if err != nil || unpaid.GetMoney() != 0 || unpaid.GetXu() != 37000 {
		t.Fatalf("unpaid = %v, %v", unpaid, err)
	}
	shipped := e.delivered(t, true)
	_, err = e.h.QuoteUndo(buyerCtxForRMA(), quoteCancel(shipped.ID))
	wantReason(t, err, codes.FailedPrecondition, "ORDER_STATUS_NOT_ALLOWED")
}

func TestNobodyQuotesTheOrderOfSomebodyElse(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.delivered(t, true)
	other := e.delivered(t, true)
	id := e.claim(t, other.ID, 1000)
	asks := []*orderv1.QuoteUndoRequest{quoteAll(o), quoteReturn(o.ID, id), quoteGoodwill(o.ID, 1, 0), quoteCancel(o.ID)}
	for name, ctx := range map[string]context.Context{
		"a stranger":    sellerCtx("seller_2"),
		"a service":     serviceCtx(append(staffperm.All(), "order.read")...),
		"a view reader": scopedUser("adm-1", staffperm.ReturnView, staffperm.RefundView),
	} {
		for _, req := range asks {
			_, err := e.h.QuoteUndo(ctx, req)
			if code := codeOf(err); code != codes.PermissionDenied {
				t.Errorf("%s %T = %v", name, req.GetAsk(), err)
			}
		}
	}
	for _, req := range []*orderv1.QuoteUndoRequest{quoteReturn(o.ID, id), quoteGoodwill(o.ID, 1, 0)} {
		_, err := e.h.QuoteUndo(buyerCtxForRMA(), req)
		wantCode(t, err, codes.PermissionDenied)
	}
	for _, req := range []*orderv1.QuoteUndoRequest{quoteAll(o), quoteCancel(o.ID)} {
		_, err := e.h.QuoteUndo(rmaSeller(), req)
		wantCode(t, err, codes.PermissionDenied)
	}
	_, err := e.h.QuoteUndo(context.Background(), quoteCancel(o.ID))
	wantCode(t, err, codes.Unauthenticated)
	_, err = e.h.QuoteUndo(rmaSeller(), quoteReturn(o.ID, id))
	wantCode(t, err, codes.NotFound)
	_, err = e.h.QuoteUndo(buyerCtxForRMA(), &orderv1.QuoteUndoRequest{OrderId: o.ID})
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.h.QuoteUndo(buyerCtxForRMA(), quoteNew(o.ID, -1))
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.h.QuoteUndo(rmaSeller(), quoteGoodwill(o.ID, -1, 0))
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.h.QuoteUndo(buyerCtxForRMA(), quoteCancel("no-such-order"))
	wantCode(t, err, codes.NotFound)
}

func (r *undoViewRig) deliveredLines(t *testing.T, total, xu, shipping, discount, platform int64, items ...store.OrderItem) store.Order {
	t.Helper()
	o, err := r.orders.CreateOrder(t.Context(), store.Order{
		BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: total, XuAmount: xu, ShippingFee: shipping,
		DiscountAmount: discount, PlatformDiscountAmount: platform, Currency: "VND", Items: items,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusShipped,
		[]store.OrderStatus{store.OrderStatusPaid}, "TRK-"+o.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, r.orders, o.ID)
	return r.get(t, o.ID)
}

func (r *undoViewRig) workedLines(t *testing.T) store.Order {
	t.Helper()
	return r.deliveredLines(t, 392000, 37000, 32000, 80000, 50000,
		store.OrderItem{ListingID: "shirts", Quantity: 3, UnitPrice: 99000},
		store.OrderItem{ListingID: "bundled", Quantity: 1, UnitPrice: 180000})
}

func (r *undoViewRig) asked(t *testing.T, ret store.OrderReturn) store.OrderReturn {
	t.Helper()
	made, err := r.returns.CreateReturnCapped(t.Context(), ret, now())
	if err != nil {
		t.Fatal(err)
	}
	return made
}

func viewClaim(o store.Order, key string, item int, units int32) store.OrderReturn {
	return store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", RequestKey: key,
		Lines: []store.ClaimLine{{ItemID: o.Items[item].ID, Quantity: units}},
		Kind:  orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
	}
}

func viewMoneyClaim(o store.Order, key string, amount int64) store.OrderReturn {
	return store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "r", RequestKey: key, RefundAmount: amount,
		Kind: orderv1.ReturnKind_RETURN_KIND_REFUND_ONLY, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DAMAGED,
	}
}

func (r *undoViewRig) moved(t *testing.T, id string, to store.ReturnStatus) {
	t.Helper()
	if _, err := r.returns.TransitionReturn(t.Context(), id, store.ReturnStatusPending, to, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
}

func TestAQuoteOfAClaimIsLessOnlyWhatIsUndone(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.deliveredLines(t, 230000, 0, 30000, 0, 0, store.OrderItem{ListingID: "two", Quantity: 2, UnitPrice: 100000})
	if _, err := e.returns.RefundGoodwill(t.Context(), o.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF},
		store.Goodwill{RefundID: "left", Goods: 20000, Note: "n"}, now()); err != nil {
		t.Fatal(err)
	}
	first := e.asked(t, viewClaim(o, "a", 0, 1))
	second := e.asked(t, viewClaim(o, "b", 0, 1))
	for _, id := range []string{first.ID, second.ID} {
		got, err := e.h.QuoteUndo(rmaSeller(), quoteReturn(o.ID, id))
		if err != nil {
			t.Fatal(err)
		}
		if got.GetGoodsLeft() != 180000 || got.GetShippingLeft() != 30000 {
			t.Fatalf("left = %d goods, %d shipping, want 180000 and 30000", got.GetGoodsLeft(), got.GetShippingLeft())
		}
	}
}

func TestTheQuoteNamesWhatIsLeft(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.workedLines(t)
	done := e.asked(t, viewClaim(o, "done", 0, 1))
	e.moved(t, done.ID, store.ReturnStatusApproved)
	if _, err := e.returns.RefundReturn(t.Context(), done.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	e.asked(t, viewClaim(o, "open", 0, 1))
	e.moved(t, e.asked(t, viewClaim(o, "no", 1, 1)).ID, store.ReturnStatusRejected)
	claims := e.count(t, `SELECT count(*) FROM order_returns WHERE order_id = $1`, o.ID)
	for _, reason := range []orderv1.ReturnReason{
		orderv1.ReturnReason_RETURN_REASON_UNSPECIFIED, orderv1.ReturnReason_RETURN_REASON_NOT_RECEIVED, orderv1.ReturnReason_RETURN_REASON_OTHER,
	} {
		got, err := e.h.QuoteUndo(buyerCtxForRMA(), &orderv1.QuoteUndoRequest{
			OrderId: o.ID,
			Ask:     &orderv1.QuoteUndoRequest_NewReturn{NewReturn: &orderv1.QuoteNewReturn{ReasonCode: reason}},
		})
		if err != nil {
			t.Fatal(err)
		}
		lines := got.GetLines()
		if len(lines) != 2 || lines[0].GetQuantityLeft() != 1 || lines[1].GetQuantityLeft() != 1 ||
			got.GetClaimLimit() != 397000-2*82396 || got.GetGoodsBlocked() ||
			got.GetGoodsValue() != 0 || got.GetShippingValue() != 0 || got.GetMoney() != 0 || got.GetAskedValue() != 0 {
			t.Fatalf("%v: quote = %v", reason, got)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM order_returns WHERE order_id = $1`, o.ID); n != claims {
		t.Fatalf("a quote wrote claims: %d, was %d", n, claims)
	}
}

func TestTheQuoteSaysThatAReturnIsBlocked(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.workedLines(t)
	money := e.asked(t, viewMoneyClaim(o, "money", 100000))
	none := &orderv1.QuoteUndoRequest{OrderId: o.ID, Ask: &orderv1.QuoteUndoRequest_NewReturn{NewReturn: &orderv1.QuoteNewReturn{}}}
	oneUnit := &orderv1.QuoteUndoRequest{OrderId: o.ID, Ask: &orderv1.QuoteUndoRequest_NewReturn{NewReturn: &orderv1.QuoteNewReturn{
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
		Lines: []*orderv1.OrderItemUnits{{OrderItemId: o.Items[0].ID, Quantity: 1}},
	}}}
	got, err := e.h.QuoteUndo(buyerCtxForRMA(), none)
	if err != nil || !got.GetGoodsBlocked() || got.GetClaimLimit() != 297000 {
		t.Fatalf("beside a claim without goods = %v, %v", got, err)
	}
	_, err = e.h.QuoteUndo(buyerCtxForRMA(), oneUnit)
	wantReason(t, err, codes.FailedPrecondition, "CLAIMED_WITHOUT_GOODS")
	rest, err := e.h.QuoteUndo(buyerCtxForRMA(), quoteNew(o.ID, 297000))
	if err != nil || rest.GetGoodsValue() != 297000 || rest.GetShippingValue() != 0 {
		t.Fatalf("the rest without goods = %v, %v", rest, err)
	}
	e.moved(t, money.ID, store.ReturnStatusRejected)
	got, err = e.h.QuoteUndo(buyerCtxForRMA(), none)
	if err != nil || got.GetGoodsBlocked() || got.GetClaimLimit() != 397000 {
		t.Fatalf("after the rejection = %v, %v", got, err)
	}
	unit, err := e.h.QuoteUndo(buyerCtxForRMA(), oneUnit)
	if err != nil || unit.GetGoodsValue() != 82396 {
		t.Fatalf("the unit = %v, %v", unit, err)
	}
}
