package rpc_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type scopedPromotion struct {
	idlePromotion
	scope     promotionv1.VoucherScope
	lostReply bool
	subtotals []int64
	held      map[string]bool
}

func (p *scopedPromotion) ValidateAndReserve(_ context.Context, in *promotionv1.ValidateAndReserveRequest, _ ...grpc.CallOption) (*promotionv1.ValidateAndReserveResponse, error) {
	p.subtotals = append(p.subtotals, in.GetCartSubtotal())
	p.held[in.GetReservationId()] = true
	if p.lostReply {
		return nil, status.Error(codes.Unavailable, "reply lost")
	}
	return &promotionv1.ValidateAndReserveResponse{Valid: true, DiscountAmount: 1000, VoucherId: "vch_1", Scope: p.scope}, nil
}

func (p *scopedPromotion) BindReservation(context.Context, *promotionv1.BindReservationRequest, ...grpc.CallOption) (*promotionv1.BindReservationResponse, error) {
	return &promotionv1.BindReservationResponse{Bound: true}, nil
}

func (p *scopedPromotion) ReleaseReservation(_ context.Context, in *promotionv1.ReleaseReservationRequest, _ ...grpc.CallOption) (*promotionv1.ReleaseReservationResponse, error) {
	delete(p.held, in.GetReservationId())
	return &promotionv1.ReleaseReservationResponse{Released: true}, nil
}

func twoShopCheckout(t *testing.T, promo *scopedPromotion) (*rpc.OrderHandler, *fake.InMemoryOrderRepository) {
	t.Helper()
	promo.held = map[string]bool{}
	orders := fake.NewInMemoryOrderRepository()
	carts := fake.NewInMemoryCartRepository()
	for _, it := range []store.CartItem{
		{UserID: "buyer_1", ListingID: "lst_a", Quantity: 1, UnitPrice: 6000, SellerID: "sa", Title: "a"},
		{UserID: "buyer_1", ListingID: "lst_b", Quantity: 1, UnitPrice: 4000, SellerID: "sb", Title: "b"},
	} {
		if _, err := carts.AddItem(context.Background(), it); err != nil {
			t.Fatal(err)
		}
	}
	svc := newSvc(t, orders, carts, nil, upstreamtest.NewDomain(map[string]int32{"lst_a": 5, "lst_b": 5}), nil, nil,
		order.WithPromotionClient(promo))
	return newHandler(t, svc, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, nil), orders
}

func TestCreateOrderVoucherCodeIsThePlatformVoucher(t *testing.T) {
	promo := &scopedPromotion{scope: promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM}
	h, _ := twoShopCheckout(t, promo)
	resp, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{VoucherCode: "PLAT"})
	if err != nil {
		t.Fatal(err)
	}
	if len(promo.subtotals) != 1 || promo.subtotals[0] != 10000 {
		t.Fatalf("the voucher must be checked once on the whole cart (10000), got %v", promo.subtotals)
	}
	want := map[string]int64{"sa": 600, "sb": 400}
	if len(resp.GetOrders()) != len(want) {
		t.Fatalf("want one order per shop, got %d", len(resp.GetOrders()))
	}
	for _, o := range resp.GetOrders() {
		if o.GetPlatformVoucherCode() != "PLAT" || o.GetVoucherCode() != "" ||
			o.GetPlatformDiscountAmount() != want[o.GetSellerId()] || o.GetDiscountAmount() != want[o.GetSellerId()] {
			t.Fatalf("seller %s: platform=%q shop=%q platform_discount=%d discount=%d, want PLAT, empty, %d", o.GetSellerId(),
				o.GetPlatformVoucherCode(), o.GetVoucherCode(), o.GetPlatformDiscountAmount(), o.GetDiscountAmount(), want[o.GetSellerId()])
		}
	}
}

func TestCreateOrderVoucherCodeRefusesAShopVoucher(t *testing.T) {
	promo := &scopedPromotion{scope: promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP}
	h, orders := twoShopCheckout(t, promo)
	_, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{VoucherCode: "SHOPA"})
	wantCode(t, err, codes.FailedPrecondition)
	if !strings.Contains(err.Error(), "wrong_slot") {
		t.Fatalf("want the wrong-slot reason, got %v", err)
	}
	assertNothingLeft(t, promo, orders)
}

func TestCreateOrderVoucherCodeLostReplyReleasesTheHold(t *testing.T) {
	promo := &scopedPromotion{lostReply: true}
	h, orders := twoShopCheckout(t, promo)
	_, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{VoucherCode: "PLAT"})
	if err == nil {
		t.Fatal("want an error")
	}
	assertNothingLeft(t, promo, orders)
	wantCode(t, err, codes.Unavailable)
}

func assertNothingLeft(t *testing.T, promo *scopedPromotion, orders *fake.InMemoryOrderRepository) {
	t.Helper()
	if l, _ := orders.ListBuyerOrders(context.Background(), "buyer_1", 0); len(l) != 0 {
		t.Fatalf("no order may exist: %v", l)
	}
	if len(promo.held) != 0 {
		t.Fatalf("voucher holds left behind: %v", promo.held)
	}
}

func TestAVoucherCodeIsStoredUpperCaseAndTrimmed(t *testing.T) {
	for name, req := range map[string]*orderv1.CreateOrderRequest{
		"voucher_code":          {VoucherCode: " save10 "},
		"platform_voucher_code": {PlatformVoucherCode: " save10 "},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := twoShopCheckout(t, &scopedPromotion{scope: promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM})
			resp, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), req)
			if err != nil {
				t.Fatal(err)
			}
			for _, o := range resp.GetOrders() {
				if got := o.GetVoucherCode() + o.GetPlatformVoucherCode(); got != "SAVE10" {
					t.Fatalf("voucher codes of the order = %q, want SAVE10", got)
				}
			}
		})
	}
}

func TestACodeInTwoSpellingsIsARepeat(t *testing.T) {
	h, _ := twoShopCheckout(t, &scopedPromotion{scope: promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP})
	_, err := h.CreateOrder(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.CreateOrderRequest{
		PlatformVoucherCode: "SAVE10", ShopVouchers: []*orderv1.ShopVoucher{{SellerId: "sa", Code: " save10"}},
	})
	wantReason(t, err, codes.InvalidArgument, "VOUCHER_CODE_REPEATED")
}
