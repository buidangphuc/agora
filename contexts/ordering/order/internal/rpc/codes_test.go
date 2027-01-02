package rpc_test

import (
	"context"
	"maps"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func wantNumbers(t *testing.T, err error, code codes.Code, reason string, metadata map[string]string) {
	t.Helper()
	if got := status.Code(err); got != code {
		t.Fatalf("code = %v, want %v (%v)", got, code, err)
	}
	for _, d := range status.Convert(err).Details() {
		info, ok := d.(*errdetails.ErrorInfo)
		if !ok {
			continue
		}
		if info.GetReason() != reason || !maps.Equal(info.GetMetadata(), metadata) {
			t.Fatalf("reason %s %v, want %s %v", info.GetReason(), info.GetMetadata(), reason, metadata)
		}
		return
	}
	t.Fatalf("no reason on %v, want %s", err, reason)
}

func TestTheShippingFeeAnswerIsCodesAndNumbers(t *testing.T) {
	h := newHandler(t, newSvc(t, &mockOrderServiceRepo{}, nil, nil, nil, nil, nil), nil, nil)
	hanoi, haiphong, hcm := identityv1.Province_PROVINCE_HA_NOI, identityv1.Province_PROVINCE_HAI_PHONG, identityv1.Province_PROVINCE_HO_CHI_MINH
	for _, tc := range []struct {
		name     string
		from, to identityv1.Province
		subtotal int64
		fee      int64
		free     bool
		zone     orderv1.ShippingZone
	}{
		{"same province", hanoi, hanoi, 1000, 20000, false, orderv1.ShippingZone_SHIPPING_ZONE_SAME_PROVINCE},
		{"same region", hanoi, haiphong, 1000, 30000, false, orderv1.ShippingZone_SHIPPING_ZONE_SAME_REGION},
		{"other region", hanoi, hcm, 1000, 35000, false, orderv1.ShippingZone_SHIPPING_ZONE_OTHER_REGION},
		{"free", hanoi, hcm, 500000, 0, true, orderv1.ShippingZone_SHIPPING_ZONE_OTHER_REGION},
		{"no province", 0, 0, 0, 35000, false, orderv1.ShippingZone_SHIPPING_ZONE_UNSPECIFIED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := h.CalculateShippingFee(context.Background(), &orderv1.CalculateShippingFeeRequest{ShipFromProvince: tc.from, Province: tc.to, ItemsSubtotal: tc.subtotal})
			if err != nil {
				t.Fatal(err)
			}
			if res.GetShippingFee() != tc.fee || res.GetIsFreeShipping() != tc.free || res.GetZone() != tc.zone {
				t.Errorf("fee %d free %v zone %v, want %d %v %v", res.GetShippingFee(), res.GetIsFreeShipping(), res.GetZone(), tc.fee, tc.free, tc.zone)
			}
			if res.GetMinFee() != 20000 || res.GetMaxFee() != 35000 || res.GetFreeShippingFrom() != 500000 {
				t.Errorf("range %d to %d, free from %d", res.GetMinFee(), res.GetMaxFee(), res.GetFreeShippingFrom())
			}
			if textOf(res, "message") != "" {
				t.Errorf("message = %q, want none", textOf(res, "message"))
			}
		})
	}
}

func TestTheSagaViewIsCodes(t *testing.T) {
	r := newSagaRig(t)
	check := func(res *orderv1.GetSagaStateResponse, want map[string]orderv1.SagaStepDetail) {
		t.Helper()
		got := steps(res)
		for name, detail := range want {
			if got[name].GetDetailCode() != detail || textOf(got[name], "detail") != "" {
				t.Errorf("%s: detail code %v text %q, want %v and no text", name, got[name].GetDetailCode(), textOf(got[name], "detail"), detail)
			}
		}
		if textOf(res, "current_step") != "" || textOf(res, "compensation_reason") != "" {
			t.Errorf("current_step %q compensation_reason %q, want none", textOf(res, "current_step"), textOf(res, "compensation_reason"))
		}
	}
	check(r.view(t), map[string]orderv1.SagaStepDetail{
		"created":      orderv1.SagaStepDetail_SAGA_STEP_DETAIL_ORDER_RECORDED,
		"reserved":     orderv1.SagaStepDetail_SAGA_STEP_DETAIL_STOCK_HELD,
		"payment":      orderv1.SagaStepDetail_SAGA_STEP_DETAIL_PAYMENT_AWAITED,
		"confirmation": orderv1.SagaStepDetail_SAGA_STEP_DETAIL_CONFIRMATION_AWAITED,
	})
	if _, err := r.h.CancelOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CancelOrderRequest{Id: r.order.ID}); err != nil {
		t.Fatal(err)
	}
	check(r.view(t), map[string]orderv1.SagaStepDetail{
		"payment":      orderv1.SagaStepDetail_SAGA_STEP_DETAIL_CANCELLED_BEFORE_PAYMENT,
		"compensation": orderv1.SagaStepDetail_SAGA_STEP_DETAIL_STOCK_GIVEN_BACK,
	})
}

func TestAnOrderCarriesTheReturnWindow(t *testing.T) {
	repo := &mockOrderServiceRepo{orders: map[string]store.Order{"o1": {ID: "o1", BuyerID: "buyer_1", SellerID: "seller_1"}}}
	h := newHandler(t, newSvc(t, repo, nil, nil, nil, nil, nil), nil, nil)
	res, err := h.GetOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.GetOrderRequest{Id: "o1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.GetOrder().GetReturnWindowSeconds(); got != 1296000 {
		t.Errorf("return_window_seconds = %d, want 1296000", got)
	}
}

func TestOrderRefusalsOfALimitCarryTheNumbers(t *testing.T) {
	ended := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	repo := &mockOrderServiceRepo{orders: map[string]store.Order{
		"late":    {ID: "late", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusCompleted, TotalAmount: 1000, DeliveredAt: &ended, ReturnWindowEndsAt: &ended},
		"shipped": {ID: "shipped", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusShipped, TotalAmount: 1000, DeliveredAt: &ended},
	}}
	returns := fake.NewInMemoryReturnRepository()
	h := newHandler(t, newSvc(t, repo, nil, returns, nil, nil, nil), nil, nil)
	buyer, seller := incomingPrincipalCtx("buyer_1", "buyer"), incomingPrincipalCtx("seller_1", "seller")
	ask := func(req *orderv1.CreateReturnRequestRequest) error {
		_, err := h.CreateReturnRequest(buyer, req)
		return err
	}
	var lines []*orderv1.OrderItemUnits
	for range 201 {
		lines = append(lines, &orderv1.OrderItemUnits{OrderItemId: "i", Quantity: 1})
	}
	_, queryErr := h.ListSellerOrders(seller, &orderv1.ListSellerOrdersRequest{Query: strings.Repeat("a", 101)})
	window := "1296000"

	wantNumbers(t, ask(claimAmount("late", "broken", 100)), codes.FailedPrecondition, "RETURN_WINDOW_CLOSED",
		map[string]string{"window_seconds": window, "ends_at": "2026-03-01T09:00:00Z"})
	wantNumbers(t, ask(claimAmount("shipped", "broken", 5000)), codes.InvalidArgument, "REFUND_AMOUNT_INVALID",
		map[string]string{"amount_left": "1000"})
	wantNumbers(t, ask(claimAmount("shipped", strings.Repeat("ă", 501), 100)), codes.InvalidArgument, "NOTE_TOO_LONG",
		map[string]string{"max": "500"})
	wantNumbers(t, ask(claimUnits("shipped", "broken", lines)), codes.InvalidArgument, "TOO_MANY_LINES",
		map[string]string{"max": "200"})
	wantNumbers(t, queryErr, codes.InvalidArgument, "QUERY_TOO_LONG", map[string]string{"max": "100"})
}

func TestNotesOfStaffThatAreTooLongCarryTheLimit(t *testing.T) {
	h := newHandler(t, newSvc(t, &mockOrderServiceRepo{}, nil, nil, nil, nil, nil), nil, nil)
	staff := scopedUser("staff_1", "return.decide", "cod_flag.decide", "dispute.decide", "order.goodwill_refund", "staff")
	long := func(n int) string { return strings.Repeat("a", n) }
	_, cash := h.CloseCashClaim(staff, &orderv1.CloseCashClaimRequest{ReturnId: "r", Note: long(501)})
	_, flag := h.ResolveSellerCodFlag(staff, &orderv1.ResolveSellerCodFlagRequest{Id: "f", Outcome: orderv1.SellerCodFlagOutcome_SELLER_COD_FLAG_OUTCOME_DISMISSED, Note: long(501)})
	_, hold := h.CloseDisputeHold(staff, &orderv1.CloseDisputeHoldRequest{ReturnId: "r", Note: long(501)})
	_, goodwill := h.CreateGoodwillRefund(staff, &orderv1.CreateGoodwillRefundRequest{OrderId: "o", RefundId: "g", GoodsAmount: 1, Note: long(501)})
	for name, tc := range map[string]struct {
		err error
		max string
	}{"cash claim": {cash, "500"}, "cod flag": {flag, "500"}, "dispute hold": {hold, "500"}, "goodwill": {goodwill, "500"}} {
		t.Run(name, func(t *testing.T) {
			wantNumbers(t, tc.err, codes.InvalidArgument, "NOTE_TOO_LONG", map[string]string{"max": tc.max})
		})
	}
}

func TestBundleRefusalsCarryTheNumbers(t *testing.T) {
	r := newBundleRPCRig(t)
	r.domain.listings["lst_b"].Stock = 2
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	_, short := r.h.AddBundleToCart(buyer, &orderv1.AddBundleToCartRequest{BundleId: "bnd_ab", Quantity: 3})
	wantNumbers(t, short, codes.FailedPrecondition, "BUNDLE_OUT_OF_STOCK", map[string]string{"quantity_left": "2"})
	_, many := r.h.AddBundleToCart(buyer, &orderv1.AddBundleToCartRequest{BundleId: "bnd_ab", Quantity: 100})
	wantNumbers(t, many, codes.InvalidArgument, "BUNDLE_QUANTITY_INVALID", map[string]string{"min": "1", "max": "99"})
}

func textOf(m proto.Message, field protoreflect.Name) string {
	r := m.ProtoReflect()
	return r.Get(r.Descriptor().Fields().ByName(field)).String()
}
