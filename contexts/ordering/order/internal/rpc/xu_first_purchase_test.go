package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type richXu struct{ idleXu }

func (richXu) GetXuBalance(context.Context, *promotionv1.GetXuBalanceRequest, ...grpc.CallOption) (*promotionv1.GetXuBalanceResponse, error) {
	return &promotionv1.GetXuBalanceResponse{BalanceXu: 500}, nil
}

func TestTheCheckoutSaysThatAFirstPurchaseIsNeeded(t *testing.T) {
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	h, _, _, orders := addressCheckout(t, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, order.WithXuClient(richXu{}))
	orders.SetMoneyPurchase("buyer_1", false)
	preview := func() *orderv1.PreviewCheckoutResponse {
		t.Helper()
		got, err := h.PreviewCheckout(buyer, &orderv1.PreviewCheckoutRequest{XuAmount: 1 << 40})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	before := preview()
	if !before.GetXuAvailable() || before.GetXuBalance() != 500 || before.GetXuUsable() != 0 || before.GetXuAmount() != 0 ||
		before.GetXuRefusal() != orderv1.CheckoutXuRefusal_CHECKOUT_XU_REFUSAL_FIRST_PURCHASE_NEEDED {
		t.Errorf("preview = %v, want 500 xu, none usable, and the refusal", before)
	}
	_, err := h.CreateOrder(buyer, &orderv1.CreateOrderRequest{XuAmount: 1})
	wantRefusal(t, err, codes.FailedPrecondition, order.ErrXuFirstPurchaseNeeded.Error(), "XU_FIRST_PURCHASE_NEEDED")

	if _, err := orders.CreateOrder(t.Context(), store.Order{Items: oneLine(5000), BuyerID: "buyer_1", Status: store.OrderStatusCompleted, TotalAmount: 5000}); err != nil {
		t.Fatal(err)
	}
	after := preview()
	if after.GetXuUsable() != 500 || after.GetXuAmount() != 500 || after.GetTotalAmount() != before.GetTotalAmount()-500 ||
		after.GetXuRefusal() != orderv1.CheckoutXuRefusal_CHECKOUT_XU_REFUSAL_UNSPECIFIED {
		t.Errorf("preview after the purchase = %v, want all 500 xu used", after)
	}
}
