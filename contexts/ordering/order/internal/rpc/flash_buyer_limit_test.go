package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type limitedFlash struct {
	promotionv1.FlashSaleServiceClient
	left    int64
	refusal promotionv1.FlashSaleRefusal
}

func (f limitedFlash) GetActiveFlashSale(context.Context, *promotionv1.GetActiveFlashSaleRequest, ...grpc.CallOption) (*promotionv1.GetActiveFlashSaleResponse, error) {
	return &promotionv1.GetActiveFlashSaleResponse{
		Active:         true,
		Campaign:       &promotionv1.FlashSaleCampaign{Id: "c1", SalePrice: 350000, StockCap: 10, PerBuyerLimit: 2},
		BuyerRemaining: proto.Int64(f.left),
	}, nil
}

func (f limitedFlash) ReserveFlashSaleStock(context.Context, *promotionv1.ReserveFlashSaleStockRequest, ...grpc.CallOption) (*promotionv1.ReserveFlashSaleStockResponse, error) {
	return &promotionv1.ReserveFlashSaleStockResponse{Refusal: f.refusal}, nil
}

func (f limitedFlash) ReleaseFlashSaleStock(context.Context, *promotionv1.ReleaseFlashSaleStockRequest, ...grpc.CallOption) (*promotionv1.ReleaseFlashSaleStockResponse, error) {
	return &promotionv1.ReleaseFlashSaleStockResponse{Released: true}, nil
}

func TestTheBuyerLimitRefusalCarriesTheNumber(t *testing.T) {
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	for name, tc := range map[string]struct {
		flash   limitedFlash
		allowed string
	}{
		"counted before the hold": {limitedFlash{left: 0}, "0"},
		"refused at the hold":     {limitedFlash{left: 2, refusal: promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_BUYER_LIMIT}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := flashLineHandler(t, order.WithOrderFlashSaleClient(tc.flash)).CreateOrder(buyer, &orderv1.CreateOrderRequest{})
			wantRefusal(t, err, codes.FailedPrecondition, "flash sale limit per buyer exceeded", "FLASH_BUYER_LIMIT")
			for _, d := range status.Convert(err).Details() {
				if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetMetadata()["allowed"] != tc.allowed {
					t.Errorf("metadata = %v, want allowed %q", info.GetMetadata(), tc.allowed)
				}
			}
		})
	}
}
