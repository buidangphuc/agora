package rpc_test

import (
	"testing"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func TestAReserveRefusalCarriesTheContractValue(t *testing.T) {
	f := startHoldServer(t, nil)
	live := f.seed(t, "", 5)
	first, err := f.fc.ReserveFlashSaleStock(orderSvc(t), reserveReq("first", live, 4))
	if err != nil || !first.GetReserved() || first.GetRefusal() != promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_UNSPECIFIED {
		t.Fatalf("first reserve: %v %+v", err, first)
	}
	cheaper := reserveReq("price", live, 1)
	cheaper.ExpectedSalePrice--
	unknown := reserveReq("unknown", live, 1)
	unknown.CampaignId = "no-such-campaign"
	for want, req := range map[promotionv1.FlashSaleRefusal]*promotionv1.ReserveFlashSaleStockRequest{
		promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_NOT_ACTIVE:         unknown,
		promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_PRICE_CHANGED:      cheaper,
		promotionv1.FlashSaleRefusal_FLASH_SALE_REFUSAL_INSUFFICIENT_STOCK: reserveReq("many", live, 2),
	} {
		r, err := f.fc.ReserveFlashSaleStock(orderSvc(t), req)
		if err != nil || r.GetReserved() || r.GetRefusal() != want {
			t.Errorf("reserve = %+v, %v; want refusal %v", r, err, want)
		}
	}
}
