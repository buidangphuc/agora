package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func deliveryHandler(t *testing.T, status store.OrderStatus, addr store.Address, change ...func(*store.Order)) (*rpc.OrderHandler, *fakeAudit, string) {
	t.Helper()
	orders := fake.NewInMemoryOrderRepository()
	placed := store.Order{
		BuyerID: "buyer_1", SellerID: "sa", Status: status, ShippingAddress: addr,
		Items: []store.OrderItem{{ListingID: "l-1", Title: "Áo thun", VariantName: "Đỏ, M", Quantity: 2, UnitPrice: 50000}},
	}
	for _, c := range change {
		c(&placed)
	}
	o, err := orders.CreateOrder(context.Background(), placed)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	w := &fakeAudit{}
	svc := newSvc(t, orders, fake.NewInMemoryCartRepository(), nil, nil, nil, discardLogger())
	return newHandler(t, svc, idleAddress{}, discardLogger(), opts(w)...), w, o.ID
}

var lan = store.Address{
	RecipientName: "Lan", Phone: "0901234567", Street: "12 Lê Lợi",
	Province: int32(identityv1.Province_PROVINCE_HO_CHI_MINH), ProvinceName: "Hồ Chí Minh",
	WardCode: "26740", WardName: "Phường Sài Gòn",
}

var parcelItems = []*orderv1.DeliveryItem{{Title: "Áo thun", VariantName: "Đỏ, M", Quantity: 2}}

func TestStaffWhoSeeShipmentsReadTheDeliveryDetails(t *testing.T) {
	h, w, id := deliveryHandler(t, store.OrderStatusShipped, lan)

	got, err := h.GetDeliveryDetails(scopedUser("ship_1", staffperm.ShipmentView), &orderv1.GetDeliveryDetailsRequest{OrderId: id})
	if err != nil {
		t.Fatalf("GetDeliveryDetails: %v", err)
	}
	want := &orderv1.GetDeliveryDetailsResponse{
		RecipientName: "Lan", Phone: "0901234567", Street: "12 Lê Lợi", WardName: "Phường Sài Gòn",
		Province: identityv1.Province_PROVINCE_HO_CHI_MINH, Items: parcelItems,
	}
	if !proto.Equal(got, want) {
		t.Fatalf("response = %v, want %v", got, want)
	}
	wantAudit(t, w, auditCall{Actor: "ship_1", Action: auditx.ActionOrderDeliveryView, TargetType: auditx.TargetOrder, TargetID: id})
}

func TestNobodyElseReadsTheDeliveryDetails(t *testing.T) {
	for name, tc := range map[string]struct {
		ctx  context.Context
		code codes.Code
	}{
		"visitor":               {context.Background(), codes.Unauthenticated},
		"buyer of the order":    {buyerUser(), codes.PermissionDenied},
		"seller of the order":   {sellerUser(), codes.PermissionDenied},
		"order.view":            {scopedUser("s1", staffperm.OrderView), codes.PermissionDenied},
		"shipment.edit":         {scopedUser("s2", staffperm.ShipmentEdit), codes.PermissionDenied},
		"old admin scopes":      {scopedUser("s3", "admin", "order.admin"), codes.PermissionDenied},
		"service":               {serviceCtx("order.read"), codes.PermissionDenied},
		"service with the name": {serviceCtx(staffperm.ShipmentView), codes.PermissionDenied},
	} {
		t.Run(name, func(t *testing.T) {
			h, w, id := deliveryHandler(t, store.OrderStatusShipped, lan)
			got, err := h.GetDeliveryDetails(tc.ctx, &orderv1.GetDeliveryDetailsRequest{OrderId: id})
			wantCode(t, err, tc.code)
			if got != nil || w.n() != 0 {
				t.Fatalf("response = %v, audit calls = %d, want none", got, w.n())
			}
		})
	}
}

func TestDeliveryDetailsOnlyWhileTheOrderIsShipped(t *testing.T) {
	staff := scopedUser("ship_1", staffperm.ShipmentView)
	for name, state := range map[string]store.OrderStatus{
		"pending": store.OrderStatusPending, "paid": store.OrderStatusPaid,
		"completed": store.OrderStatusCompleted, "cancelled": store.OrderStatusCancelled,
	} {
		t.Run(name, func(t *testing.T) {
			h, w, id := deliveryHandler(t, state, lan)
			got, err := h.GetDeliveryDetails(staff, &orderv1.GetDeliveryDetailsRequest{OrderId: id})
			wantCode(t, err, codes.FailedPrecondition)
			if got != nil || w.n() != 0 {
				t.Fatalf("response = %v, audit calls = %d, want none", got, w.n())
			}
		})
	}
}

func TestDeliveryDetailsOfNoOrder(t *testing.T) {
	h, w, _ := deliveryHandler(t, store.OrderStatusShipped, lan)
	staff := scopedUser("ship_1", staffperm.ShipmentView)

	_, err := h.GetDeliveryDetails(staff, &orderv1.GetDeliveryDetailsRequest{OrderId: "nope"})
	wantCode(t, err, codes.NotFound)
	_, err = h.GetDeliveryDetails(staff, &orderv1.GetDeliveryDetailsRequest{})
	wantCode(t, err, codes.InvalidArgument)
	if w.n() != 0 {
		t.Fatalf("audit calls = %d, want 0", w.n())
	}
}

func TestNoAddressWhenTheAuditIsDown(t *testing.T) {
	h, w, id := deliveryHandler(t, store.OrderStatusShipped, lan)
	w.err = errAuditDown

	got, err := h.GetDeliveryDetails(scopedUser("ship_1", staffperm.ShipmentView), &orderv1.GetDeliveryDetailsRequest{OrderId: id})
	wantCode(t, err, codes.Unavailable)
	if got != nil {
		t.Fatalf("response = %v, want none", got)
	}
}

func TestAnErasedBuyerHasNoDeliveryText(t *testing.T) {
	h, _, id := deliveryHandler(t, store.OrderStatusShipped, store.Address{}, func(o *store.Order) { o.BuyerErased = true })

	got, err := h.GetDeliveryDetails(scopedUser("ship_1", staffperm.ShipmentView), &orderv1.GetDeliveryDetailsRequest{OrderId: id})
	if err != nil {
		t.Fatalf("GetDeliveryDetails: %v", err)
	}
	if want := (&orderv1.GetDeliveryDetailsResponse{Erased: true, Items: parcelItems}); !proto.Equal(got, want) {
		t.Fatalf("response = %v, want %v", got, want)
	}
}
