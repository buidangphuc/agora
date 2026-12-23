package rpc_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func wantRefusal(t *testing.T, err error, code codes.Code, message, reason string) {
	t.Helper()
	st := status.Convert(err)
	if st.Code() != code || st.Message() != message {
		t.Fatalf("status = %v %q, want %v %q", st.Code(), st.Message(), code, message)
	}
	var infos []*errdetails.ErrorInfo
	for _, d := range st.Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok {
			infos = append(infos, info)
		}
	}
	if len(infos) != 1 || infos[0].GetReason() != reason || infos[0].GetDomain() != "team-order" {
		t.Fatalf("error info = %v, want one with reason %s and domain team-order", infos, reason)
	}
}

func cartOf(t *testing.T, item store.CartItem) *fake.InMemoryCartRepository {
	t.Helper()
	carts := fake.NewInMemoryCartRepository()
	if _, err := carts.AddItem(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	return carts
}

func TestCheckoutRefusalsCarryAReason(t *testing.T) {
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	create := func(h *rpc.OrderHandler, req *orderv1.CreateOrderRequest) error {
		_, err := h.CreateOrder(buyer, req)
		return err
	}
	preview := func(h *rpc.OrderHandler, req *orderv1.PreviewCheckoutRequest) error {
		_, err := h.PreviewCheckout(buyer, req)
		return err
	}
	for _, tc := range []struct {
		name    string
		call    func(t *testing.T) error
		code    codes.Code
		message string
		reason  string
	}{
		{"price changed", func(t *testing.T) error {
			return create(flashLineHandler(t), &orderv1.CreateOrderRequest{})
		}, codes.FailedPrecondition, "price changed", "PRICE_CHANGED"},
		{"price changed on preview", func(t *testing.T) error {
			return preview(flashLineHandler(t), &orderv1.PreviewCheckoutRequest{})
		}, codes.FailedPrecondition, "price changed", "PRICE_CHANGED"},
		{"promotion unavailable", func(t *testing.T) error {
			return create(flashLineHandler(t, order.WithOrderFlashSaleClient(downFlash{})), &orderv1.CreateOrderRequest{})
		}, codes.Unavailable, "promotion service unavailable; please retry", "PROMOTION_UNAVAILABLE"},
		{"address changed", func(t *testing.T) error {
			h, _, _, _ := addressCheckout(t, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}})
			confirmed := proto.Clone(addrA()).(*identityv1.Address)
			confirmed.Street = "9 Old St"
			return create(h, &orderv1.CreateOrderRequest{ConfirmedAddress: confirmed})
		}, codes.FailedPrecondition, "address changed", "ADDRESS_CHANGED"},
		{"address missing", func(t *testing.T) error {
			h, _, _, _ := addressCheckout(t, &fakeAddrClient{})
			return create(h, &orderv1.CreateOrderRequest{})
		}, codes.FailedPrecondition, "address not found", "ADDRESS_NOT_FOUND"},
		{"address missing on preview", func(t *testing.T) error {
			h, _, _, _ := addressCheckout(t, &fakeAddrClient{})
			return preview(h, &orderv1.PreviewCheckoutRequest{AddressId: "addr_gone"})
		}, codes.FailedPrecondition, "address not found", "ADDRESS_NOT_FOUND"},
		{"address service down", func(t *testing.T) error {
			h, _, _, _ := addressCheckout(t, &fakeAddrClient{err: status.Error(codes.Unavailable, "down")})
			return create(h, &orderv1.CreateOrderRequest{})
		}, codes.Unavailable, "address service unavailable; please retry", "ADDRESS_UNAVAILABLE"},
		{"empty cart", func(t *testing.T) error {
			h, _, _ := checkoutHandler(t)
			return create(h, &orderv1.CreateOrderRequest{ItemIds: []string{"ci_nope"}})
		}, codes.FailedPrecondition, "cart is empty", "CART_EMPTY"},
		{"empty cart on preview", func(t *testing.T) error {
			h, _, _ := checkoutHandler(t)
			return preview(h, &orderv1.PreviewCheckoutRequest{ItemIds: []string{"ci_nope"}})
		}, codes.FailedPrecondition, "cart is empty", "CART_EMPTY"},
		{"own listing", func(t *testing.T) error {
			carts := cartOf(t, store.CartItem{UserID: "buyer_1", ListingID: "lst_1", Quantity: 1, UnitPrice: 1000, SellerID: "buyer_1", Title: "item"})
			svc := newSvc(t, fake.NewInMemoryOrderRepository(), carts, nil, nil, upstreamtest.NewDomain(map[string]int32{"lst_1": 10}), nil, nil)
			return create(newHandler(t, svc, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, nil), &orderv1.CreateOrderRequest{})
		}, codes.FailedPrecondition, "cannot buy your own listing", "OWN_LISTING"},
		{"out of stock", func(t *testing.T) error {
			h, domain, _ := checkoutHandler(t)
			domain.SetStock("lst_1", 1)
			return create(h, &orderv1.CreateOrderRequest{})
		}, codes.ResourceExhausted, "stock reservation failed: insufficient stock", "OUT_OF_STOCK"},
		{"reservation lost", func(t *testing.T) error {
			h, domain, _ := checkoutHandler(t)
			domain.CommitErr = func(string) error { return status.Error(codes.NotFound, "reservation not found") }
			return create(h, &orderv1.CreateOrderRequest{})
		}, codes.FailedPrecondition, "item no longer reserved; please retry checkout", "RESERVATION_LOST"},
		{"voucher rejected", func(t *testing.T) error {
			h, _ := twoShopCheckout(t, &scopedPromotion{scope: promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP})
			return create(h, &orderv1.CreateOrderRequest{VoucherCode: "SHOPA"})
		}, codes.FailedPrecondition, "voucher rejected: voucher cannot be used in this slot", "VOUCHER_REJECTED"},
		{"voucher named twice", func(t *testing.T) error {
			h, _, _ := voucherCheckout(t)
			return create(h, &orderv1.CreateOrderRequest{PlatformVoucherCode: "SAME", ShopVouchers: []*orderv1.ShopVoucher{{SellerId: "s1", Code: "SAME"}}})
		}, codes.InvalidArgument, "a voucher code can be used only once", "VOUCHER_COMBINATION_INVALID"},
		{"two vouchers for one shop", func(t *testing.T) error {
			h, _, _ := voucherCheckout(t)
			return preview(h, &orderv1.PreviewCheckoutRequest{ShopVouchers: []*orderv1.ShopVoucher{{SellerId: "s1", Code: "A"}, {SellerId: "s1", Code: "B"}}})
		}, codes.InvalidArgument, "only one shop voucher per seller", "VOUCHER_COMBINATION_INVALID"},
		{"checkout switched off", func(t *testing.T) error {
			svc := newSvc(t, fake.NewInMemoryOrderRepository(), fake.NewInMemoryCartRepository(), nil, nil, nil, nil, nil)
			return create(newHandler(t, svc, nil, nil, withFlags(fakeFlags{enabled: false})), &orderv1.CreateOrderRequest{})
		}, codes.FailedPrecondition, "checkout is temporarily unavailable", "CHECKOUT_DISABLED"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantRefusal(t, tc.call(t), tc.code, tc.message, tc.reason)
		})
	}
}

func TestCheckoutInProgressCarriesAReason(t *testing.T) {
	h, domain, _ := checkoutHandler(t)
	entered, release := make(chan struct{}), make(chan struct{})
	domain.ReserveErr = func(*listingv1.ReserveStockRequest) error {
		close(entered)
		<-release
		return nil
	}
	ctx := withKey(incomingPrincipalCtx("buyer_1", "buyer"), "K-slow")
	done := make(chan error, 1)
	go func() { _, err := h.CreateOrder(ctx, &orderv1.CreateOrderRequest{}); done <- err }()
	<-entered
	_, err := h.CreateOrder(ctx, &orderv1.CreateOrderRequest{})
	close(release)
	if ferr := <-done; ferr != nil {
		t.Fatal(ferr)
	}
	wantRefusal(t, err, codes.Aborted, "checkout with this idempotency key is in progress; retry", "CHECKOUT_IN_PROGRESS")
}

func TestOrderAndReturnRefusalsCarryAReason(t *testing.T) {
	closed := time.Now().Add(-time.Hour)
	repo := &mockOrderServiceRepo{orders: map[string]store.Order{
		"cancelled": {ID: "cancelled", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusCancelled, TotalAmount: 1000},
		"shipped":   {ID: "shipped", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusShipped, TotalAmount: 1000},
		"returned":  {ID: "returned", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusShipped, TotalAmount: 1000},
		"late":      {ID: "late", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.OrderStatusCompleted, TotalAmount: 1000, ReturnWindowEndsAt: &closed},
	}}
	returns := fake.NewInMemoryReturnRepository()
	for _, r := range []store.OrderReturn{
		{ID: "ret_all", OrderID: "returned", BuyerID: "buyer_1", SellerID: "seller_1", RefundAmount: 1000, Status: store.ReturnStatusApproved},
		{ID: "ret_done", OrderID: "returned", BuyerID: "buyer_1", SellerID: "seller_1", Status: store.ReturnStatusRefunded},
	} {
		if _, err := returns.CreateReturn(context.Background(), r); err != nil {
			t.Fatal(err)
		}
	}
	h := newHandler(t, newSvc(t, repo, nil, returns, nil, nil, nil, nil), nil, nil)
	buyer, seller := incomingPrincipalCtx("buyer_1", "buyer"), incomingPrincipalCtx("seller_1", "seller")
	askReturn := func(orderID string, amount int64) error {
		_, err := h.CreateReturnRequest(buyer, &orderv1.CreateReturnRequestRequest{OrderId: orderID, Reason: "broken", RefundAmount: amount})
		return err
	}
	moveReturn := func(id string, to orderv1.ReturnStatus) error {
		_, err := h.UpdateReturnStatus(seller, &orderv1.UpdateReturnStatusRequest{Id: id, Status: to})
		return err
	}
	_, cancelErr := h.CancelOrder(buyer, &orderv1.CancelOrderRequest{Id: "cancelled"})
	_, confirmErr := h.ConfirmReceipt(buyer, &orderv1.ConfirmReceiptRequest{Id: "cancelled"})
	_, updateErr := h.UpdateOrderStatus(seller, &orderv1.UpdateOrderStatusRequest{Id: "cancelled", Status: orderv1.OrderStatus_ORDER_STATUS_COMPLETED})

	for _, tc := range []struct {
		name    string
		err     error
		code    codes.Code
		message string
		reason  string
	}{
		{"cancel", cancelErr, codes.FailedPrecondition, "order cannot be cancelled in its current status", "ORDER_STATUS_NOT_ALLOWED"},
		{"confirm receipt", confirmErr, codes.FailedPrecondition, "order is not shipped", "ORDER_STATUS_NOT_ALLOWED"},
		{"seller update", updateErr, codes.FailedPrecondition, "invalid order status transition", "ORDER_STATUS_NOT_ALLOWED"},
		{"return window", askReturn("late", 100), codes.FailedPrecondition, "return window closed", "RETURN_WINDOW_CLOSED"},
		{"return status", askReturn("cancelled", 100), codes.FailedPrecondition, "order cannot be returned in its current status", "ORDER_NOT_RETURNABLE"},
		{"nothing left", askReturn("returned", 0), codes.FailedPrecondition, "order has no returnable amount left", "NOTHING_TO_RETURN"},
		{"refund too high", askReturn("shipped", 5000), codes.InvalidArgument, "invalid refund amount", "REFUND_AMOUNT_INVALID"},
		{"return transition", moveReturn("ret_done", orderv1.ReturnStatus_RETURN_STATUS_APPROVED), codes.FailedPrecondition, "invalid return status transition", "RETURN_STATUS_NOT_ALLOWED"},
		{"refund of a cash order", moveReturn("ret_all", orderv1.ReturnStatus_RETURN_STATUS_REFUNDED), codes.FailedPrecondition, order.ErrNotPaidOnline.Error(), "ORDER_NOT_PAID_ONLINE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantRefusal(t, tc.err, tc.code, tc.message, tc.reason)
		})
	}
}

func TestShipmentRefusalsCarryAReason(t *testing.T) {
	r := newOrderRig(t, &fakeAudit{})
	r.add(t, "ord_other", store.OrderStatusPaid)
	r.add(t, "ord_gone", store.OrderStatusCancelled)
	if _, err := r.h.CreateShipment(sellerUser(), shipReq("ord_other", "SPX")); err != nil {
		t.Fatal(err)
	}
	_, err := r.h.CreateShipment(sellerUser(), shipReq("ord_p", "SPX"))
	wantRefusal(t, err, codes.AlreadyExists, "tracking code is already in use", "TRACKING_CODE_TAKEN")
	_, err = r.h.CreateShipment(sellerUser(), &orderv1.CreateShipmentRequest{OrderId: "ord_gone", Carrier: "SPX", TrackingCode: "TRK-2"})
	wantRefusal(t, err, codes.FailedPrecondition, "order cannot be shipped in its current status", "ORDER_STATUS_NOT_ALLOWED")
}

func TestCartRefusalsCarryAReason(t *testing.T) {
	r := newBundleRPCRig(t)
	r.domain.listings["lst_b"].Stock = 0
	buyer := incomingPrincipalCtx("buyer_1", "buyer")

	_, err := r.h.AddToCart(buyer, &orderv1.AddToCartRequest{ListingId: "lst_missing", Quantity: 1})
	wantRefusal(t, err, codes.NotFound, "not found", "LISTING_NOT_FOUND")
	_, err = r.h.UpdateCartItem(buyer, &orderv1.UpdateCartItemRequest{ItemId: "ci_missing", Quantity: 1})
	wantRefusal(t, err, codes.NotFound, "cart item not found", "CART_ITEM_NOT_FOUND")
	_, err = r.h.RemoveFromCart(buyer, &orderv1.RemoveFromCartRequest{ItemId: "ci_missing"})
	wantRefusal(t, err, codes.NotFound, "cart item not found", "CART_ITEM_NOT_FOUND")
	_, err = r.h.AddBundleToCart(buyer, &orderv1.AddBundleToCartRequest{BundleId: "bnd_missing", Quantity: 1})
	wantRefusal(t, err, codes.NotFound, "bundle not found", "BUNDLE_NOT_FOUND")
	_, err = r.h.AddBundleToCart(buyer, &orderv1.AddBundleToCartRequest{BundleId: "bnd_ab", Quantity: 1})
	wantRefusal(t, err, codes.FailedPrecondition, "bundle unavailable: insufficient stock", "BUNDLE_UNAVAILABLE")
}

func TestRefusalLogHasTheReasonAndNoPersonalData(t *testing.T) {
	const contact = "0900000009"
	for _, tc := range []struct {
		name   string
		reason string
		call   func(t *testing.T, logger *slog.Logger) error
	}{
		{"out of stock", "OUT_OF_STOCK", func(t *testing.T, logger *slog.Logger) error {
			carts := cartOf(t, store.CartItem{UserID: "buyer_secret", ListingID: "lst_1", Quantity: 2, UnitPrice: 1000, SellerID: "s1", Title: "call " + contact})
			svc := newSvc(t, fake.NewInMemoryOrderRepository(), carts, nil, nil, upstreamtest.NewDomain(map[string]int32{"lst_1": 1}), nil, logger)
			h := newHandler(t, svc, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, logger)
			_, err := h.CreateOrder(incomingPrincipalCtx("buyer_secret", "buyer"), &orderv1.CreateOrderRequest{})
			return err
		}},
		{"promotion down", "PROMOTION_UNAVAILABLE", func(t *testing.T, logger *slog.Logger) error {
			carts := cartOf(t, store.CartItem{UserID: "buyer_secret", ListingID: "lst_1", Quantity: 1, UnitPrice: 1000, SellerID: "s1", Title: "item"})
			promo := &scopedPromotion{lostReply: true, held: map[string]bool{}}
			svc := newSvc(t, fake.NewInMemoryOrderRepository(), carts, nil, nil, upstreamtest.NewDomain(map[string]int32{"lst_1": 5}), nil, logger, order.WithPromotionClient(promo))
			h := newHandler(t, svc, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, logger)
			_, err := h.CreateOrder(incomingPrincipalCtx("buyer_secret", "buyer"), &orderv1.CreateOrderRequest{PlatformVoucherCode: contact})
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := tc.call(t, slog.New(slog.NewJSONHandler(&buf, nil))); err == nil {
				t.Fatal("want a refusal")
			}
			logs := buf.String()
			if n := strings.Count(logs, `"reason":"`+tc.reason+`"`); n != 1 {
				t.Fatalf("records with reason %s = %d, want 1:\n%s", tc.reason, n, logs)
			}
			for _, secret := range []string{contact, "buyer_secret"} {
				if strings.Contains(logs, secret) {
					t.Fatalf("logs carry %q:\n%s", secret, logs)
				}
			}
		})
	}
}
