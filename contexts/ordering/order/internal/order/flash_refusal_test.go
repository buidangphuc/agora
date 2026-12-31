package order_test

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestTheHoldRefusalIsDecidedByTheContractValue(t *testing.T) {
	for name, tc := range map[string]struct {
		resp  *promotionv1.ReserveFlashSaleStockResponse
		want  error
		price int64
	}{
		"buyer limit": {&promotionv1.ReserveFlashSaleStockResponse{
			Refusal: promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_BUYER_LIMIT,
		}, order.ErrFlashBuyerLimit, 350000},
		"the old text decides nothing": {&promotionv1.ReserveFlashSaleStockResponse{
			Refusal: promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_PRICE_CHANGED, Reason: "buyer_limit", //nolint:staticcheck
		}, order.ErrPriceChanged, 500000},
	} {
		t.Run(name, func(t *testing.T) {
			r := newFlashRig(t, true)
			r.limitedSale("lst_1", 350000, 2)
			r.addLine(t, "b1", "lst_1", 2, 350000)
			r.flash.reserveFn = func(int, *promotionv1.ReserveFlashSaleStockRequest) (*promotionv1.ReserveFlashSaleStockResponse, error) {
				return tc.resp, nil
			}
			if _, err := r.checkout("b1", ""); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if got := r.cartPrice(t, "b1", "lst_1"); got != tc.price {
				t.Errorf("cart price = %d, want %d", got, tc.price)
			}
		})
	}
}
