package rpc_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/open-feature/go-sdk/openfeature"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/flags"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type mockOrderServiceRepo struct {
	orders map[string]store.Order
}

func (m *mockOrderServiceRepo) CreateOrder(_ context.Context, o store.Order) (store.Order, error) {
	if m.orders == nil {
		m.orders = make(map[string]store.Order)
	}
	m.orders[o.ID] = o
	return o, nil
}

func (m *mockOrderServiceRepo) GetOrder(_ context.Context, id string) (store.Order, error) {
	if o, ok := m.orders[id]; ok {
		return o, nil
	}
	return store.Order{}, store.ErrOrderNotFound
}

func (m *mockOrderServiceRepo) ListBuyerOrders(_ context.Context, buyerID string, _ int32) ([]store.Order, error) {
	var list []store.Order
	for _, o := range m.orders {
		if o.BuyerID == buyerID {
			list = append(list, o)
		}
	}
	return list, nil
}

func (m *mockOrderServiceRepo) ListSellerOrders(_ context.Context, sellerID string, _ store.SellerOrdersFilter) (store.SellerOrdersResult, error) {
	var list []store.Order
	for _, o := range m.orders {
		if o.SellerID == sellerID {
			list = append(list, o)
		}
	}
	return store.SellerOrdersResult{Orders: list, Total: int64(len(list))}, nil
}

func (m *mockOrderServiceRepo) UpdateOrderStatusFrom(_ context.Context, id string, to store.OrderStatus, from []store.OrderStatus, trackingNumber string, _ ...store.StatusOption) (store.Order, error) {
	o, ok := m.orders[id]
	if !ok {
		return store.Order{}, store.ErrOrderNotFound
	}
	allowed := false
	for _, st := range from {
		if o.Status == st {
			allowed = true
		}
	}
	if !allowed {
		return store.Order{}, store.ErrStatusConflict
	}
	o.Status = to
	if trackingNumber != "" {
		o.TrackingNumber = trackingNumber
	}
	if to == store.OrderStatusPaid {
		now := time.Now()
		o.PaidAt = &now
	}
	m.orders[id] = o
	return o, nil
}

func incomingPrincipalCtx(userID, _ string) context.Context {
	return incomingPrincipalCtxFrom(context.Background(), userID)
}

func incomingPrincipalCtxFrom(ctx context.Context, userID string) context.Context {
	p := &commonv1.Principal{
		Id:     userID,
		Type:   commonv1.PrincipalType_PRINCIPAL_TYPE_USER,
		Scopes: []string{"order.read", "order.write"},
	}
	return withPrincipal(ctx, p)
}

func serviceCtx(scopes ...string) context.Context {
	return withPrincipal(context.Background(), &commonv1.Principal{
		Id: "svc_1", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE, Scopes: scopes,
	})
}

func TestOrderHandler_CalculateShippingFee(t *testing.T) {
	svc := newSvc(t, nil, nil, nil, nil, nil, nil, nil)
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))
	ctx := context.Background()

	t.Run("Free Shipping Over 500k", func(t *testing.T) {
		res, err := h.CalculateShippingFee(ctx, &orderv1.CalculateShippingFeeRequest{
			Province:      identityv1.Province_PROVINCE_HA_NOI,
			ItemsSubtotal: 600000,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !res.IsFreeShipping {
			t.Errorf("expected free shipping")
		}
		if res.ShippingFee != 0 {
			t.Errorf("expected 0 fee, got %d", res.ShippingFee)
		}
	})

	t.Run("Standard City Shipping", func(t *testing.T) {
		res, err := h.CalculateShippingFee(ctx, &orderv1.CalculateShippingFeeRequest{
			Province:         identityv1.Province_PROVINCE_HA_NOI,
			ShipFromProvince: identityv1.Province_PROVINCE_HA_NOI,
			ItemsSubtotal:    200000,
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.IsFreeShipping {
			t.Errorf("expected not free shipping")
		}
		if res.ShippingFee != 20000 {
			t.Errorf("expected 20000, got %d", res.ShippingFee)
		}
	})
}

func killSwitchRig(t *testing.T, ev flagsEvaluator) (*rpc.OrderHandler, *upstreamtest.Domain, *fake.InMemoryOrderRepository) {
	t.Helper()
	domain := upstreamtest.NewDomain(map[string]int32{"lst_1": 10})
	orders := fake.NewInMemoryOrderRepository()
	carts := fake.NewInMemoryCartRepository()
	if _, err := carts.AddItem(context.Background(), store.CartItem{
		UserID: "buyer_1", ListingID: "lst_1", Quantity: 2, UnitPrice: 1000, SellerID: "s1", Title: "item",
	}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, orders, carts, nil, nil, domain, nil, nil)
	return newHandler(t, svc, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, nil, withFlags(ev)), domain, orders
}

func ordersOf(t *testing.T, orders *fake.InMemoryOrderRepository, buyer string) int {
	t.Helper()
	list, err := orders.ListBuyerOrders(context.Background(), buyer, 0)
	if err != nil {
		t.Fatal(err)
	}
	return len(list)
}

// Scenario: Kill-switch off blocks CreateOrder
func TestOrderHandler_CreateOrder_KillSwitchOff(t *testing.T) {
	h, domain, orders := killSwitchRig(t, fakeFlags{enabled: false})
	_, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{})
	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("expected FailedPrecondition, got %v", err)
	}
	if msg := status.Convert(err).Message(); msg != "checkout is temporarily unavailable" {
		t.Fatalf("message = %q, want %q", msg, "checkout is temporarily unavailable")
	}
	if domain.Calls.Reserve != 0 || domain.Stock("lst_1") != 10 {
		t.Fatalf("no reservation may exist: reserve calls %d, stock %d", domain.Calls.Reserve, domain.Stock("lst_1"))
	}
	if n := ordersOf(t, orders, "buyer_1"); n != 0 {
		t.Fatalf("orders = %d, want 0", n)
	}
}

// Scenario: Kill-switch on allows CreateOrder
func TestOrderHandler_CreateOrder_KillSwitchOn(t *testing.T) {
	h, _, orders := killSwitchRig(t, fakeFlags{enabled: true})
	res, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{})
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if len(res.GetOrders()) != 1 {
		t.Fatalf("response orders = %d, want 1", len(res.GetOrders()))
	}
	if n := ordersOf(t, orders, "buyer_1"); n != 1 {
		t.Fatalf("orders = %d, want 1", n)
	}
}

type erroringFlagProvider struct{ openfeature.NoopProvider }

func (erroringFlagProvider) BooleanEvaluation(_ context.Context, _ string, def bool, _ openfeature.FlattenedContext) openfeature.BoolResolutionDetail {
	d := openfeature.BoolResolutionDetail{Value: def}
	d.ResolutionError = openfeature.NewGeneralResolutionError("flipt unreachable")
	d.Reason = openfeature.ErrorReason
	return d
}

// Scenario: A flag outage fails open
func TestOrderHandler_CreateOrder_FlagProviderErrorFailsOpen(t *testing.T) {
	client, err := flags.NewWithProvider(context.Background(), erroringFlagProvider{}, time.Second, discardLogger())
	if err != nil {
		t.Fatalf("flags.NewWithProvider: %v", err)
	}
	h, _, orders := killSwitchRig(t, client)
	if _, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{}); err != nil {
		t.Fatalf("CreateOrder must proceed when the flag provider errors: %v", err)
	}
	if n := ordersOf(t, orders, "buyer_1"); n != 1 {
		t.Fatalf("orders = %d, want 1", n)
	}
}

func TestOrderHandler_GetSagaState(t *testing.T) {
	repo := &mockOrderServiceRepo{
		orders: map[string]store.Order{
			"ord_123": {
				ID:          "ord_123",
				BuyerID:     "buyer_1",
				TotalAmount: 100000,
				Status:      store.OrderStatusPending,
			},
		},
	}
	svc := newSvc(t, repo, nil, nil, nil, nil, nil, nil)
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))
	ctx := incomingPrincipalCtx("buyer_1", "buyer")

	res, err := h.GetSagaState(ctx, &orderv1.GetSagaStateRequest{OrderId: "ord_123"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Steps) != 4 {
		t.Errorf("expected 4 saga steps, got %d", len(res.Steps))
	}
}

func TestOrderHandler_ForceFailSaga(t *testing.T) {
	repo := &mockOrderServiceRepo{
		orders: map[string]store.Order{
			"ord_123": {
				ID:          "ord_123",
				BuyerID:     "buyer_1",
				TotalAmount: 100000,
				Status:      store.OrderStatusPending,
			},
		},
	}
	svc := newSvc(t, repo, nil, nil, nil, nil, nil, nil)
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))
	ctx := adminCtx()

	res, err := h.ForceFailSaga(ctx, &orderv1.ForceFailSagaRequest{OrderId: "ord_123"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Success {
		t.Errorf("expected success true")
	}
}

func TestOrderHandler_RMA(t *testing.T) {
	orderRepo := &mockOrderServiceRepo{
		orders: map[string]store.Order{
			"ord_comp": {
				ID:          "ord_comp",
				BuyerID:     "buyer_1",
				SellerID:    "seller_1",
				TotalAmount: 300000,
				Status:      store.OrderStatusCompleted,
				DeliveredAt: new(time.Time),
			},
		},
	}
	returnRepo := fake.NewInMemoryReturnRepository()
	svc := newSvc(t, orderRepo, nil, returnRepo, nil, nil, nil, nil)
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))

	buyerCtx := incomingPrincipalCtx("buyer_1", "buyer")
	sellerCtx := incomingPrincipalCtx("seller_1", "seller")

	// 1. Create Return Request
	createResp, err := h.CreateReturnRequest(buyerCtx, &orderv1.CreateReturnRequestRequest{
		OrderId:      "ord_comp",
		Reason:       "Hàng nhận được không đúng mẫu",
		RefundAmount: 300000,
	})
	if err != nil {
		t.Fatalf("CreateReturnRequest failed: %v", err)
	}
	if createResp.GetReturnRequest().GetId() == "" {
		t.Errorf("expected return request ID")
	}
	if createResp.GetReturnRequest().GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_PENDING {
		t.Errorf("expected PENDING status")
	}

	returnID := createResp.GetReturnRequest().GetId()

	// 2. Get Return Request (as Buyer)
	getResp, err := h.GetReturnRequest(buyerCtx, &orderv1.GetReturnRequestRequest{Id: returnID})
	if err != nil {
		t.Fatalf("GetReturnRequest failed: %v", err)
	}
	if getResp.GetReturnRequest().GetReason() != "Hàng nhận được không đúng mẫu" {
		t.Errorf("unexpected reason: %s", getResp.GetReturnRequest().GetReason())
	}

	// 3. Decide the return (as Seller -> APPROVED)
	updateResp, err := h.DecideReturn(sellerCtx, &orderv1.DecideReturnRequest{
		ReturnId: returnID,
		Decision: orderv1.ReturnDecision_RETURN_DECISION_APPROVE,
	})
	if err != nil {
		t.Fatalf("DecideReturn failed: %v", err)
	}
	if updateResp.GetReturnRequest().GetStatus() != orderv1.ReturnStatus_RETURN_STATUS_APPROVED {
		t.Errorf("expected APPROVED, got %v", updateResp.GetReturnRequest().GetStatus())
	}
}

func TestOrderHandler_GetOrder_DeliveredAt(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	repo := &mockOrderServiceRepo{orders: map[string]store.Order{
		"ord_d": {ID: "ord_d", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusShipped, DeliveredAt: &at},
		"ord_n": {ID: "ord_n", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusShipped},
	}}
	h := newHandler(t, newSvc(t, repo, nil, nil, nil, nil, nil, nil), nil, nil, withAudit(&fakeAudit{}))
	got, err := h.GetOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.GetOrderRequest{Id: "ord_d"})
	if err != nil {
		t.Fatal(err)
	}
	if !got.GetOrder().GetDeliveredAt().AsTime().Equal(at) {
		t.Errorf("delivered_at = %v, want %v", got.GetOrder().GetDeliveredAt(), at)
	}
	got, err = h.GetOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.GetOrderRequest{Id: "ord_n"})
	if err != nil {
		t.Fatal(err)
	}
	if got.GetOrder().GetDeliveredAt() != nil {
		t.Errorf("delivered_at = %v, want unset", got.GetOrder().GetDeliveredAt())
	}
}

var parcelCode = regexp.MustCompile(`^CC[0-9]{10}$`)

func TestOrderHandler_Shipment(t *testing.T) {
	shipmentRepo := fake.NewInMemoryShipmentRepository()
	orderRepo := fake.NewInMemoryOrderRepositoryWith(shipmentRepo)
	if _, err := orderRepo.CreateOrder(context.Background(), store.Order{ID: "ord_ship", BuyerID: "buyer_1", SellerID: "seller_1", TotalAmount: 250000, Status: store.OrderStatusPaid, ShopID: "shop_1", ShipFromProvince: 1, ShippingAddress: store.Address{Province: 2}}); err != nil {
		t.Fatal(err)
	}
	svc := newSvc(t, orderRepo, nil, nil, shipmentRepo, nil, nil, nil)
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))

	sellerCtx := incomingPrincipalCtx("seller_1", "seller")

	// 1. Create Shipment
	shipResp, err := h.CreateShipment(sellerCtx, &orderv1.CreateShipmentRequest{
		OrderId: "ord_ship",
		Carrier: "Chuồn Chuồn",
	})
	if err != nil {
		t.Fatalf("CreateShipment failed: %v", err)
	}
	code := shipResp.GetShipment().GetTrackingCode()
	if !parcelCode.MatchString(code) {
		t.Fatalf("expected a parcel code, got %q", code)
	}
	if len(shipResp.GetShipment().GetCheckpoints()) != 0 {
		t.Errorf("expected no checkpoint")
	}

	// 2. Get Shipment Tracking
	trackResp, err := h.GetShipmentTracking(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.GetShipmentTrackingRequest{
		OrderId: shipResp.GetShipment().GetOrderId(),
	})
	if err != nil {
		t.Fatalf("GetShipmentTracking failed: %v", err)
	}
	if trackResp.GetShipment().GetOrderId() != "ord_ship" {
		t.Errorf("expected orderId ord_ship, got %s", trackResp.GetShipment().GetOrderId())
	}

	byCode, err := h.GetShipmentTracking(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.GetShipmentTrackingRequest{TrackingCode: code})
	if err != nil {
		t.Fatalf("GetShipmentTracking by code failed: %v", err)
	}
	if byCode.GetShipment().GetOrderId() != "ord_ship" {
		t.Errorf("expected orderId ord_ship by code, got %s", byCode.GetShipment().GetOrderId())
	}
}

func TestOrderHandler_UpdateOrderStatus_Authz(t *testing.T) {
	newHandler := func(st store.OrderStatus) *rpc.OrderHandler {
		repo := &mockOrderServiceRepo{orders: map[string]store.Order{
			"ord_1": sendable(store.Order{ID: "ord_1", BuyerID: "buyer_1", SellerID: "seller_1", Status: st}),
		}}
		return newHandler(t, newSvc(t, repo, nil, nil, nil, nil, nil, nil), nil, nil, withAudit(&fakeAudit{}))
	}
	req := func(to orderv1.OrderStatus) *orderv1.UpdateOrderStatusRequest {
		return &orderv1.UpdateOrderStatusRequest{Id: "ord_1", Status: to}
	}
	adminCtx := withPrincipal(context.Background(), &commonv1.Principal{
		Id: "admin_1", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER, Scopes: []string{staffperm.OrderEdit},
	})
	anonCtx := withPrincipal(context.Background(), &commonv1.Principal{
		Id: "anonymous", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS,
	})

	t.Run("no principal denied", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPaid).UpdateOrderStatus(context.Background(), req(orderv1.OrderStatus_ORDER_STATUS_SHIPPED))
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("want Unauthenticated, got %v", err)
		}
	})
	t.Run("anonymous principal denied", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPaid).UpdateOrderStatus(anonCtx, req(orderv1.OrderStatus_ORDER_STATUS_SHIPPED))
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("want Unauthenticated, got %v", err)
		}
	})
	t.Run("buyer denied", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPaid).UpdateOrderStatus(incomingPrincipalCtx("buyer_1", "buyer"), req(orderv1.OrderStatus_ORDER_STATUS_SHIPPED))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", err)
		}
	})
	t.Run("other user denied", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPaid).UpdateOrderStatus(incomingPrincipalCtx("seller_2", "seller"), req(orderv1.OrderStatus_ORDER_STATUS_SHIPPED))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", err)
		}
	})
	t.Run("seller ships paid order", func(t *testing.T) {
		res, err := newHandler(store.OrderStatusPaid).UpdateOrderStatus(incomingPrincipalCtx("seller_1", "seller"), req(orderv1.OrderStatus_ORDER_STATUS_SHIPPED))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.GetOrder().GetStatus() != orderv1.OrderStatus_ORDER_STATUS_SHIPPED {
			t.Fatalf("want SHIPPED, got %v", res.GetOrder().GetStatus())
		}
	})
	t.Run("admin completes shipped order", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusShipped).UpdateOrderStatus(adminCtx, req(orderv1.OrderStatus_ORDER_STATUS_COMPLETED))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", err)
		}
	})
	t.Run("seller cannot set PAID", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPending).UpdateOrderStatus(incomingPrincipalCtx("seller_1", "seller"), req(orderv1.OrderStatus_ORDER_STATUS_PAID))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied (spec: a seller cannot mark an order paid), got %v", err)
		}
	})
	t.Run("admin cannot set PAID", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPending).UpdateOrderStatus(adminCtx, req(orderv1.OrderStatus_ORDER_STATUS_PAID))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied (spec: a seller cannot mark an order paid), got %v", err)
		}
	})
	t.Run("completed order cannot be reopened", func(t *testing.T) {
		h := newHandler(store.OrderStatusCompleted)
		if _, err := h.UpdateOrderStatus(incomingPrincipalCtx("seller_1", "seller"), req(orderv1.OrderStatus_ORDER_STATUS_PENDING)); err == nil {
			t.Fatal("reopening a completed order must fail")
		}
	})
	t.Run("paid straight to completed is refused", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPaid).UpdateOrderStatus(incomingPrincipalCtx("seller_1", "seller"), req(orderv1.OrderStatus_ORDER_STATUS_COMPLETED))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", err)
		}
	})
	t.Run("seller cannot cancel through UpdateOrderStatus", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPending).UpdateOrderStatus(incomingPrincipalCtx("seller_1", "seller"), req(orderv1.OrderStatus_ORDER_STATUS_CANCELLED))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", err)
		}
	})
	t.Run("seller ships a pending (COD) order", func(t *testing.T) {
		if _, err := newHandler(store.OrderStatusPending).UpdateOrderStatus(incomingPrincipalCtx("seller_1", "seller"), req(orderv1.OrderStatus_ORDER_STATUS_SHIPPED)); err != nil {
			t.Fatalf("COD hand-over must be allowed: %v", err)
		}
	})
	t.Run("invalid transition rejected", func(t *testing.T) {
		_, err := newHandler(store.OrderStatusPending).UpdateOrderStatus(incomingPrincipalCtx("seller_1", "seller"), req(orderv1.OrderStatus_ORDER_STATUS_COMPLETED))
		if status.Code(err) != codes.PermissionDenied {
			t.Fatalf("want PermissionDenied, got %v", err)
		}
	})
}

func TestOrderHandler_GetOrder_Authz(t *testing.T) {
	repo := &mockOrderServiceRepo{orders: map[string]store.Order{
		"ord_1": {ID: "ord_1", BuyerID: "buyer_1", SellerID: "seller_1"},
	}}
	h := newHandler(t, newSvc(t, repo, nil, nil, nil, nil, nil, nil), nil, nil, withAudit(&fakeAudit{}))
	principal := func(id string, typ commonv1.PrincipalType, scopes ...string) context.Context {
		return withPrincipal(context.Background(), &commonv1.Principal{Id: id, Type: typ, Scopes: scopes})
	}
	user := commonv1.PrincipalType_PRINCIPAL_TYPE_USER
	svc := commonv1.PrincipalType_PRINCIPAL_TYPE_SERVICE

	cases := []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{"no principal", context.Background(), codes.Unauthenticated},
		{"anonymous", principal("anonymous", commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS), codes.Unauthenticated},
		{"buyer", principal("buyer_1", user), codes.OK},
		{"seller", principal("seller_1", user), codes.OK},
		{"other user", principal("user_9", user, "order.read"), codes.PermissionDenied},
		{"admin", principal("admin_1", user, staffperm.OrderView), codes.OK},
		{"service with order.read", principal("service-payment", svc, "order.read"), codes.OK},
		{"service without order.read", principal("service-x", svc, "listing.read"), codes.PermissionDenied},
		{"user claiming order.read is not a service", principal("user_9", user, "order.read"), codes.PermissionDenied},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := h.GetOrder(tc.ctx, &orderv1.GetOrderRequest{Id: "ord_1"})
			if status.Code(err) != tc.want {
				t.Fatalf("want %v, got %v", tc.want, err)
			}
			if tc.want == codes.OK && res.GetOrder().GetId() != "ord_1" {
				t.Fatalf("wrong order: %v", res)
			}
		})
	}
}

func TestOrderHandler_ForceFailSaga_AdminOnly(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"buyer owner": incomingPrincipalCtx("buyer_1", "buyer"),
		"service":     serviceCtx("order.read", "order.write"),
		"anonymous":   context.Background(),
	} {
		t.Run(name, func(t *testing.T) {
			repo := &mockOrderServiceRepo{orders: map[string]store.Order{
				"ord_123": {ID: "ord_123", BuyerID: "buyer_1", Status: store.OrderStatusPending},
			}}
			h := newHandler(t, newSvc(t, repo, nil, nil, nil, nil, nil, nil), nil, nil, withAudit(&fakeAudit{}))
			_, err := h.ForceFailSaga(ctx, &orderv1.ForceFailSagaRequest{OrderId: "ord_123"})
			want := codes.PermissionDenied
			if name == "anonymous" {
				want = status.Code(err)
				if want == codes.OK {
					t.Fatal("anonymous must be refused")
				}
			}
			if status.Code(err) != want {
				t.Fatalf("want %v, got %v", want, err)
			}
			if repo.orders["ord_123"].Status != store.OrderStatusPending {
				t.Fatalf("order must be unchanged, got %v", repo.orders["ord_123"].Status)
			}
		})
	}
}

func TestOrderHandler_CreateOrder_UserOnly(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"service":       serviceCtx("order.write", "admin"),
		"admin service": serviceCtx("admin"),
	} {
		t.Run(name, func(t *testing.T) {
			// Kill-switch is OFF: a refusal on PermissionDenied proves the type check runs first.
			h := newHandler(t, newSvc(t, nil, nil, nil, nil, nil, nil, nil), nil, nil,
				withFlags(fakeFlags{enabled: false}))
			_, err := h.CreateOrder(ctx, &orderv1.CreateOrderRequest{})
			if status.Code(err) != codes.PermissionDenied {
				t.Fatalf("want PermissionDenied, got %v", err)
			}
		})
	}
	h, domain, orders := checkoutHandler(t)
	if _, err := h.CreateOrder(serviceCtx("order.write"), &orderv1.CreateOrderRequest{}); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("want PermissionDenied, got %v", err)
	}
	if domain.Calls.Reserve != 0 || domain.Stock("lst_1") != 10 {
		t.Fatalf("nothing may be reserved: calls %d stock %d", domain.Calls.Reserve, domain.Stock("lst_1"))
	}
	if l, _ := orders.ListBuyerOrders(context.Background(), "buyer_1", 0); len(l) != 0 {
		t.Fatalf("no order may exist: %v", l)
	}
}

// Stubs so the fake satisfies store.OrderRepository (order-unpaid-expiry reminder pass).
func (m *mockOrderServiceRepo) FindReminderDue(context.Context, time.Time, time.Duration, int) ([]store.Order, error) {
	return nil, nil
}

func (m *mockOrderServiceRepo) MarkReminderSent(context.Context, string, time.Time) (store.Order, error) {
	return store.Order{}, nil
}

func TestCalculateShippingFeeWithoutProvinceNoETA(t *testing.T) {
	now := time.Date(2026, 10, 22, 3, 0, 0, 0, time.UTC)
	svc := newSvc(t, nil, nil, nil, nil, nil, nil, nil, order.WithClock(func() time.Time { return now }))
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))

	for _, province := range []identityv1.Province{0, 2, 99} {
		res, err := h.CalculateShippingFee(context.Background(), &orderv1.CalculateShippingFeeRequest{Province: province, ItemsSubtotal: 200000})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if res.GetEstimatedDeliveryDays() != 0 {
			t.Errorf("estimated_delivery_days = %d, want 0", res.GetEstimatedDeliveryDays())
		}
		if res.GetEstimatedDeliveryAt() != nil {
			t.Errorf("estimated_delivery_at = %v, want unset", res.GetEstimatedDeliveryAt())
		}
		if res.GetShippingFee() != 35000 || res.GetIsFreeShipping() {
			t.Errorf("fee fields changed: fee=%d free=%v", res.GetShippingFee(), res.GetIsFreeShipping())
		}
	}
}

func TestCalculateShippingFeeETAOnTheWire(t *testing.T) {
	now := time.Date(2026, 10, 22, 3, 0, 0, 0, time.UTC)
	svc := newSvc(t, nil, nil, nil, nil, nil, nil, nil, order.WithClock(func() time.Time { return now }))
	h := newHandler(t, svc, nil, nil, withAudit(&fakeAudit{}))

	for _, c := range []struct {
		from, province identityv1.Province
		days           int32
	}{
		{identityv1.Province_PROVINCE_HO_CHI_MINH, identityv1.Province_PROVINCE_HO_CHI_MINH, 2},
		{identityv1.Province_PROVINCE_HA_NOI, identityv1.Province_PROVINCE_HA_NOI, 2},
		{identityv1.Province_PROVINCE_HA_NOI, identityv1.Province_PROVINCE_DA_NANG, 4},
	} {
		res, err := h.CalculateShippingFee(context.Background(), &orderv1.CalculateShippingFeeRequest{ShipFromProvince: c.from, Province: c.province, ItemsSubtotal: 300000})
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", c.province, err)
		}
		if res.GetEstimatedDeliveryDays() != c.days {
			t.Errorf("%s: days = %d, want %d", c.province, res.GetEstimatedDeliveryDays(), c.days)
		}
		want := now.Add(time.Duration(c.days) * 24 * time.Hour)
		if res.GetEstimatedDeliveryAt() == nil || !res.GetEstimatedDeliveryAt().AsTime().Equal(want) {
			t.Errorf("%s: at = %v, want %v", c.province, res.GetEstimatedDeliveryAt(), want)
		}
	}
}

func (m *mockOrderServiceRepo) FindLateShipments(context.Context, time.Time, int) ([]store.Order, error) {
	return nil, nil
}

func (m *mockOrderServiceRepo) MarkShipReminderSent(context.Context, string, time.Time) (store.Order, error) {
	return store.Order{}, nil
}

func (m *mockOrderServiceRepo) FindExpired(context.Context, time.Time, int) ([]store.Order, error) {
	return nil, nil
}

func (m *mockOrderServiceRepo) ListAutoCompletable(context.Context, time.Time, int) ([]store.Order, error) {
	return nil, nil
}

func (m *mockOrderServiceRepo) ListOrdersByCheckout(context.Context, string) ([]store.Order, error) {
	return nil, nil
}

func (m *mockOrderServiceRepo) ListVoucherUnsettled(context.Context, store.VoucherSettleCursor, int) ([]store.Order, error) {
	return nil, nil
}

func (m *mockOrderServiceRepo) ClearVoucherSettleState(context.Context, string, int32) (bool, error) {
	return false, nil
}

func TestOrderHandler_CreateOrder_OwnListingRefused(t *testing.T) {
	domain := upstreamtest.NewDomain(map[string]int32{"lst_1": 10})
	orders := fake.NewInMemoryOrderRepository()
	ctx := incomingPrincipalCtx("seller_1", "seller")
	carts := fake.NewInMemoryCartRepository()
	if _, err := carts.AddItem(context.Background(), store.CartItem{
		UserID: "seller_1", ListingID: "lst_1", Quantity: 1, UnitPrice: 1000, SellerID: "seller_1", Title: "item",
	}); err != nil {
		t.Fatal(err)
	}
	h := newHandler(t, newSvc(t, orders, carts, nil, nil, domain, nil, nil),
		&fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, nil)

	_, err := h.CreateOrder(ctx, &orderv1.CreateOrderRequest{})

	if status.Code(err) != codes.FailedPrecondition || status.Convert(err).Message() != "cannot buy your own listing" {
		t.Fatalf("want FailedPrecondition 'cannot buy your own listing', got %v", err)
	}
	if n := ordersOf(t, orders, "seller_1"); n != 0 {
		t.Fatalf("orders = %d, want 0", n)
	}
	if domain.Stock("lst_1") != 10 {
		t.Fatalf("stock = %d, want 10", domain.Stock("lst_1"))
	}
}

func (m *mockOrderServiceRepo) ListFlashReleaseOwed(context.Context, time.Time, store.OwedReleaseCursor, int) ([]store.Order, error) {
	return nil, nil
}

func (m *mockOrderServiceRepo) ClearFlashReleaseOwed(context.Context, string) error { return nil }

func (m *mockOrderServiceRepo) ShipOrder(ctx context.Context, id string, from []store.OrderStatus, s store.Shipment) (store.Order, store.Shipment, error) {
	o, err := m.UpdateOrderStatusFrom(ctx, id, store.OrderStatusShipped, from, s.TrackingCode)
	return o, s, err
}

func (*mockOrderServiceRepo) ApplyUndoAnswer(context.Context, store.UndoAnswer, time.Time) (bool, error) {
	return false, nil
}

func (*mockOrderServiceRepo) AskUndosAgain(context.Context, time.Time, int) (int, error) {
	return 0, nil
}

func (*mockOrderServiceRepo) GetUndoState(context.Context, string) (store.UndoState, error) {
	return store.UndoState{}, store.ErrUndoNotFound
}

func (*mockOrderServiceRepo) RetryUndo(context.Context, string, store.By, time.Time) (paymentv1.UndoBookingState, error) {
	return 0, store.ErrUndoNotFound
}
