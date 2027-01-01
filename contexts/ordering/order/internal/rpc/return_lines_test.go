package rpc_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (r *undoViewRig) shipped(t *testing.T, o store.Order) store.Order {
	t.Helper()
	o.BuyerID, o.SellerID, o.Currency = "buyer_1", "seller_1", "VND"
	o, err := r.orders.CreateOrder(t.Context(), o)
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

func (r *undoViewRig) twoLines(t *testing.T) store.Order {
	t.Helper()
	return r.shipped(t, store.Order{
		TotalAmount: 330000, ShippingFee: 30000,
		Items: []store.OrderItem{
			{ListingID: "l1", Title: "Cup", VariantName: "Red", Quantity: 2, UnitPrice: 100000},
			{ListingID: "l2", Title: "Pot", Quantity: 1, UnitPrice: 100000},
		},
	})
}

func units(item store.OrderItem, quantity int32) *orderv1.OrderItemUnits {
	return &orderv1.OrderItemUnits{OrderItemId: item.ID, Quantity: quantity}
}

func TestAMalformedClaimIsRefused(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.twoLines(t)
	goods := func(change func(*orderv1.CreateReturnRequestRequest)) *orderv1.CreateReturnRequestRequest {
		req := claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[0], 1)})
		change(req)
		return req
	}
	money := func(change func(*orderv1.CreateReturnRequestRequest)) *orderv1.CreateReturnRequestRequest {
		req := claimAmount(o.ID, "broken", 1000)
		change(req)
		return req
	}
	var many []*orderv1.OrderItemUnits
	for i := range 201 {
		many = append(many, &orderv1.OrderItemUnits{OrderItemId: fmt.Sprint(i), Quantity: 1})
	}
	for name, req := range map[string]*orderv1.CreateReturnRequestRequest{
		"no kind": goods(func(r *orderv1.CreateReturnRequestRequest) { r.Kind = 0 }),
		"not received with goods": goods(func(r *orderv1.CreateReturnRequestRequest) {
			r.ReasonCode = orderv1.ReturnReason_RETURN_REASON_NOT_RECEIVED
		}),
		"changed mind without goods": money(func(r *orderv1.CreateReturnRequestRequest) {
			r.ReasonCode = orderv1.ReturnReason_RETURN_REASON_CHANGED_MIND
		}),
		"no reason":              goods(func(r *orderv1.CreateReturnRequestRequest) { r.ReasonCode = 0 }),
		"an amount beside lines": goods(func(r *orderv1.CreateReturnRequestRequest) { r.RefundAmount = 1000 }),
		"lines beside money":     money(func(r *orderv1.CreateReturnRequestRequest) { r.Lines = []*orderv1.OrderItemUnits{units(o.Items[0], 1)} }),
		"no line":                goods(func(r *orderv1.CreateReturnRequestRequest) { r.Lines = nil }),
		"201 lines":              goods(func(r *orderv1.CreateReturnRequestRequest) { r.Lines = many }),
		"a line twice":           goods(func(r *orderv1.CreateReturnRequestRequest) { r.Lines = append(r.Lines, r.Lines[0]) }),
		"0 units":                goods(func(r *orderv1.CreateReturnRequestRequest) { r.Lines = []*orderv1.OrderItemUnits{units(o.Items[0], 0)} }),
		"a line of another order": goods(func(r *orderv1.CreateReturnRequestRequest) {
			r.Lines[0] = &orderv1.OrderItemUnits{OrderItemId: "x", Quantity: 1}
		}),
		"no note for other": goods(func(r *orderv1.CreateReturnRequestRequest) {
			r.ReasonCode, r.Reason = orderv1.ReturnReason_RETURN_REASON_OTHER, ""
		}),
		"a note of 501 characters": goods(func(r *orderv1.CreateReturnRequestRequest) { r.Reason = strings.Repeat("a", 501) }),
		"no key":                   goods(func(r *orderv1.CreateReturnRequestRequest) { r.RequestKey = "" }),
		"a key with a space":       goods(func(r *orderv1.CreateReturnRequestRequest) { r.RequestKey = "a b" }),
	} {
		_, err := e.h.CreateReturnRequest(buyerCtxForRMA(), req)
		if codeOf(err) != codes.InvalidArgument {
			t.Errorf("%s = %v", name, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM order_returns`); n != 0 {
		t.Errorf("%d claims", n)
	}
}

func TestOnlyTheBuyerClaims(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.twoLines(t)
	req := func() *orderv1.CreateReturnRequestRequest { return claimAll(o.ID, "broken", o.Items) }
	_, err := e.h.CreateReturnRequest(context.Background(), req())
	wantCode(t, err, codes.Unauthenticated)
	for name, ctx := range map[string]context.Context{
		"the seller":     rmaSeller(),
		"another buyer":  incomingPrincipalCtx("buyer_2", "buyer"),
		"a return staff": scopedUser("adm-1", staffperm.ReturnDecide),
		"a service":      serviceCtx(append(staffperm.All(), "order.read")...),
	} {
		_, err := e.h.CreateReturnRequest(ctx, req())
		if codeOf(err) != codes.PermissionDenied {
			t.Errorf("%s = %v", name, err)
		}
	}
	if n := e.count(t, `SELECT count(*) FROM order_returns`); n != 0 {
		t.Errorf("%d claims", n)
	}
}

func TestANoteIsRequiredForOtherOnly(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.twoLines(t)
	if _, err := e.h.CreateReturnRequest(buyerCtxForRMA(), claimAll(o.ID, "", o.Items)); err != nil {
		t.Fatal(err)
	}
}

func TestARefusedClaimNamesItsReason(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.twoLines(t)
	first := claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[0], 1)})
	if _, err := e.h.CreateReturnRequest(buyerCtxForRMA(), first); err != nil {
		t.Fatal(err)
	}
	_, err := e.h.CreateReturnRequest(buyerCtxForRMA(), claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[0], 2)}))
	wantReason(t, err, codes.FailedPrecondition, "RETURN_UNITS_TAKEN")
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			if info.GetMetadata()["order_item_id"] != o.Items[0].ID || info.GetMetadata()["quantity_left"] != "1" {
				t.Errorf("metadata = %v", info.GetMetadata())
			}
		}
	}
	other := claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[1], 1)})
	other.RequestKey = first.RequestKey
	_, err = e.h.CreateReturnRequest(buyerCtxForRMA(), other)
	wantReason(t, err, codes.AlreadyExists, "REQUEST_KEY_TAKEN")
	if _, err := e.h.CreateReturnRequest(buyerCtxForRMA(), claimAmount(o.ID, "lost", 1000)); err != nil {
		t.Fatal(err)
	}
	_, err = e.h.CreateReturnRequest(buyerCtxForRMA(), claimUnits(o.ID, "broken", []*orderv1.OrderItemUnits{units(o.Items[1], 1)}))
	wantReason(t, err, codes.FailedPrecondition, "CLAIMED_WITHOUT_GOODS")
	_, err = e.h.QuoteUndo(buyerCtxForRMA(), quoteAll(o))
	wantReason(t, err, codes.FailedPrecondition, "CLAIMED_WITHOUT_GOODS")
}

func TestAQuoteNamesTheLinesAndWhatIsLeft(t *testing.T) {
	e := newUndoViewRig(t)
	o := e.twoLines(t)
	quote := func(ask *orderv1.QuoteNewReturn) *orderv1.QuoteUndoResponse {
		t.Helper()
		res, err := e.h.QuoteUndo(buyerCtxForRMA(), &orderv1.QuoteUndoRequest{OrderId: o.ID, Ask: &orderv1.QuoteUndoRequest_NewReturn{NewReturn: ask}})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	wantLines := func(res *orderv1.QuoteUndoResponse, want ...[3]int64) {
		t.Helper()
		if len(res.GetLines()) != len(want) {
			t.Fatalf("lines = %v", res.GetLines())
		}
		for i, line := range res.GetLines() {
			if got := [3]int64{int64(line.GetQuantity()), int64(line.GetQuantityLeft()), line.GetGoodsValue()}; line.GetOrderItemId() != o.Items[i].ID || got != want[i] {
				t.Errorf("line %d = %v, want %v", i, line, want[i])
			}
		}
	}
	empty := quote(&orderv1.QuoteNewReturn{})
	wantLines(empty, [3]int64{0, 2, 0}, [3]int64{0, 1, 0})
	if empty.GetClaimLimit() != 300000 || empty.GetGoodsBlocked() || empty.GetGoodsValue() != 0 || empty.GetShippingValue() != 0 ||
		empty.GetMoney() != 0 || empty.GetGoodsLeft() != 300000 || empty.GetShippingLeft() != 30000 {
		t.Errorf("what is left = %v", empty)
	}
	one := quote(&orderv1.QuoteNewReturn{
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_OTHER,
		Lines: []*orderv1.OrderItemUnits{units(o.Items[0], 1)},
	})
	wantLines(one, [3]int64{1, 2, 100000}, [3]int64{0, 1, 0})
	if one.GetGoodsValue() != 100000 || one.GetShippingValue() != 0 || one.GetClaimLimit() != 300000 {
		t.Errorf("one unit = %v", one)
	}
	if _, err := e.h.CreateReturnRequest(buyerCtxForRMA(), claimAmount(o.ID, "lost", 50000)); err != nil {
		t.Fatal(err)
	}
	blocked := quote(&orderv1.QuoteNewReturn{})
	if !blocked.GetGoodsBlocked() || blocked.GetClaimLimit() != 250000 {
		t.Errorf("blocked = %v", blocked)
	}
}
