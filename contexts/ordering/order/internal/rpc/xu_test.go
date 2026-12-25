package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type shortXu struct{ idleXu }

func (shortXu) HoldXu(context.Context, *promotionv1.HoldXuRequest, ...grpc.CallOption) (*promotionv1.HoldXuResponse, error) {
	st, _ := status.New(codes.FailedPrecondition, "not enough xu").WithDetails(&errdetails.ErrorInfo{Domain: "promotion.platform", Reason: "XU_SHORT"})
	return nil, st.Err()
}

func (shortXu) ReturnXu(context.Context, *promotionv1.ReturnXuRequest, ...grpc.CallOption) (*promotionv1.ReturnXuResponse, error) {
	return &promotionv1.ReturnXuResponse{}, nil
}

func (shortXu) ReleaseXu(context.Context, *promotionv1.ReleaseXuRequest, ...grpc.CallOption) (*promotionv1.ReleaseXuResponse, error) {
	return &promotionv1.ReleaseXuResponse{}, nil
}

func TestXuRefusalsCarryTheirReason(t *testing.T) {
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	create := func(req *orderv1.CreateOrderRequest) error {
		t.Helper()
		h, _, _, _ := addressCheckout(t, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}}, order.WithXuClient(shortXu{}))
		_, err := h.CreateOrder(buyer, req)
		return err
	}
	wrong := int64(1)
	wantRefusal(t, create(&orderv1.CreateOrderRequest{XuAmount: 1}), codes.FailedPrecondition, "not enough xu", "XU_SHORT")
	wantRefusal(t, create(&orderv1.CreateOrderRequest{XuAmount: 1 << 50}), codes.FailedPrecondition, "the amount to pay has changed", "XU_AMOUNT_CHANGED")
	wantRefusal(t, create(&orderv1.CreateOrderRequest{ExpectedTotalAmount: &wrong}), codes.FailedPrecondition, "the amount to pay has changed", "XU_AMOUNT_CHANGED")
	if err := create(&orderv1.CreateOrderRequest{XuAmount: -1}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("a negative amount = %v, want InvalidArgument", err)
	}
	h, _, _, _ := addressCheckout(t, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}})
	if _, err := h.PreviewCheckout(buyer, &orderv1.PreviewCheckoutRequest{XuAmount: -1}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("a preview of a negative amount = %v, want InvalidArgument", err)
	}
}

func TestCreateOrderRefusesTheMethodOfAFreeOrder(t *testing.T) {
	h, _, _, _ := addressCheckout(t, &fakeAddrClient{addrs: []*identityv1.Address{addrA()}})
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	_, err := h.CreateOrder(buyer, &orderv1.CreateOrderRequest{PaymentMethod: paymentv1.PaymentMethod_PAYMENT_METHOD_NOT_NEEDED})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("err = %v, want InvalidArgument", err)
	}
	got, err := h.ListBuyerOrders(buyer, &orderv1.ListBuyerOrdersRequest{})
	if err != nil || len(got.GetOrders()) != 0 {
		t.Errorf("orders = %v, %v, want none", got.GetOrders(), err)
	}
}
