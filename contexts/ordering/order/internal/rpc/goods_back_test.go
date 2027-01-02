package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (r *undoViewRig) soldTwoLines(t *testing.T, paid bool) store.Order {
	t.Helper()
	o, err := r.orders.CreateOrder(t.Context(), store.Order{
		BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 3000, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "a", Quantity: 2, UnitPrice: 1000}, {ListingID: "b", Quantity: 1, UnitPrice: 1000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if paid {
		if o, err = r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusPaid, []store.OrderStatus{store.OrderStatusPending}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusShipped,
		[]store.OrderStatus{store.OrderStatusPending, store.OrderStatusPaid}, "TRK-"+o.ID); err != nil {
		t.Fatal(err)
	}
	deliver(t, r.orders, o.ID)
	return r.get(t, o.ID)
}

func (r *undoViewRig) decidedReturn(t *testing.T) (store.Order, string) {
	t.Helper()
	o := r.soldTwoLines(t, true)
	id := r.claim(t, o.ID, 0)
	r.decide(rmaSeller(), t, id, approve)
	r.decide(rmaSeller(), t, id, refundNow)
	return o, id
}

func goodsBack(returnID string, lines ...*orderv1.OrderItemUnits) *orderv1.RecordGoodsBackRequest {
	return &orderv1.RecordGoodsBackRequest{ReturnId: returnID, Lines: lines}
}

func back(item store.OrderItem, n int32) *orderv1.OrderItemUnits {
	return &orderv1.OrderItemUnits{OrderItemId: item.ID, Quantity: n}
}

func TestAWrongAnswerIsRefused(t *testing.T) {
	r := newUndoViewRig(t)
	o, id := r.decidedReturn(t)
	other, _ := r.decidedReturn(t)
	a, b := o.Items[0], o.Items[1]
	send := func(req *orderv1.RecordGoodsBackRequest, want codes.Code) {
		t.Helper()
		if _, err := r.h.RecordGoodsBack(rmaSeller(), req); codeOf(err) != want {
			t.Errorf("%v: %v, want %v", req.GetLines(), err, want)
		}
	}
	for _, lines := range [][]*orderv1.OrderItemUnits{
		{back(a, 1)},
		{back(a, 1), back(a, 1)},
		{back(a, 1), back(other.Items[1], 0)},
		{back(a, 3), back(b, 0)},
		{back(a, -1), back(b, 0)},
	} {
		send(goodsBack(id, lines...), codes.InvalidArgument)
	}
	pending := r.claim(t, r.soldTwoLines(t, true).ID, 0)
	rejected := r.claim(t, r.soldTwoLines(t, true).ID, 0)
	r.decide(rmaSeller(), t, rejected, reject)
	closed := r.claim(t, r.soldTwoLines(t, true).ID, 0)
	r.exec(t, `UPDATE order_returns SET status = $2 WHERE id = $1`, closed, store.ReturnStatusClosed)
	money := r.claim(t, r.soldTwoLines(t, true).ID, 500)
	r.decide(rmaSeller(), t, money, approve)
	r.decide(rmaSeller(), t, money, refundNow)
	gift, err := r.h.CreateGoodwillRefund(rmaSeller(), &orderv1.CreateGoodwillRefundRequest{
		OrderId: r.soldTwoLines(t, false).ID, RefundId: "gift", GoodsAmount: 500, Note: "late",
		ReasonCode: orderv1.GoodwillReason_GOODWILL_REASON_LATE_DELIVERY,
	})
	if err != nil {
		t.Fatal(err)
	}
	var cash string
	if err := r.outbox.pool.QueryRow(context.Background(), `SELECT return_id FROM order_undos WHERE id = $1`, gift.GetUndoId()).Scan(&cash); err != nil {
		t.Fatal(err)
	}
	for _, returnID := range []string{pending, rejected, closed, money, cash} {
		_, err := r.h.RecordGoodsBack(rmaSeller(), goodsBack(returnID, back(a, 0), back(b, 0)))
		if codeOf(err) != codes.FailedPrecondition {
			t.Errorf("%s: %v", returnID, err)
			continue
		}
		wantReason(t, err, codes.FailedPrecondition, "RETURN_STATUS_NOT_ALLOWED")
	}
	if n := r.count(t, `SELECT count(*) FROM order_undo_lines WHERE restock_quantity IS NOT NULL`); n != 0 {
		t.Errorf("%d lines stored", n)
	}
}

func TestOnlyTheSellerAnswers(t *testing.T) {
	r := newUndoViewRig(t)
	o, id := r.decidedReturn(t)
	req := goodsBack(id, back(o.Items[0], 1), back(o.Items[1], 0))
	if _, err := r.h.RecordGoodsBack(context.Background(), req); codeOf(err) != codes.Unauthenticated {
		t.Errorf("visitor: %v", err)
	}
	for name, ctx := range map[string]context.Context{
		"buyer": buyerCtxForRMA(), "another seller": sellerCtx("seller_2"),
		"member": scopedUser("staff_1", staffperm.ReturnDecide), "service": serviceCtx("order.write"),
	} {
		if _, err := r.h.RecordGoodsBack(ctx, req); codeOf(err) != codes.PermissionDenied {
			t.Errorf("%s: %v", name, err)
		}
	}
	res, err := r.h.RecordGoodsBack(incomingPrincipalCtx("seller_1", "seller"), req)
	if err != nil || res.GetStockState() != orderv1.UndoStockState_UNDO_STOCK_STATE_OWED {
		t.Errorf("restricted seller: %v, %v", res, err)
	}
}
