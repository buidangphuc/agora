package order

import (
	"time"

	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const freeShippingFrom = 500000

func (s *OrderService) CalculateShippingFee(from, to identityv1.Province, itemsSubtotal int64) (int64, bool, string, int32, time.Time) {
	fee, days, message := int64(35000), int32(4), "Phí vận chuyển khác miền (35.000 VND)"
	switch {
	case !adminunits.HasProvince(from) || !adminunits.HasProvince(to):
	case from == to:
		fee, days, message = 20000, 2, "Phí vận chuyển cùng tỉnh (20.000 VND)"
	case adminunits.RegionOf(from) == adminunits.RegionOf(to):
		fee, days, message = 30000, 3, "Phí vận chuyển cùng miền (30.000 VND)"
	}
	eta := s.now().Add(time.Duration(days) * 24 * time.Hour)
	if itemsSubtotal >= freeShippingFrom {
		return 0, true, "Miễn phí vận chuyển cho đơn hàng từ 500.000 VND", days, eta
	}
	return fee, false, message, days, eta
}

func HasDeliveryUnits(a *identityv1.Address) bool {
	return adminunits.HasProvince(a.GetProvince()) && a.GetWardCode() != ""
}
