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
