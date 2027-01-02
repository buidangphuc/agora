package order

import (
	"time"

	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	FreeShippingFrom = 500000
	MinShippingFee   = 20000
	MaxShippingFee   = 35000

	sameRegionShippingFee = 30000
)

func (s *OrderService) CalculateShippingFee(from, to identityv1.Province, itemsSubtotal int64) (int64, bool, orderv1.ShippingZone, int32, time.Time) {
	fee, days, zone := int64(MaxShippingFee), int32(4), orderv1.ShippingZone_SHIPPING_ZONE_OTHER_REGION
	switch {
	case !adminunits.HasProvince(from) || !adminunits.HasProvince(to):
		zone = orderv1.ShippingZone_SHIPPING_ZONE_UNSPECIFIED
	case from == to:
		fee, days, zone = MinShippingFee, 2, orderv1.ShippingZone_SHIPPING_ZONE_SAME_PROVINCE
	case adminunits.RegionOf(from) == adminunits.RegionOf(to):
		fee, days, zone = sameRegionShippingFee, 3, orderv1.ShippingZone_SHIPPING_ZONE_SAME_REGION
	}
	eta := s.now().Add(time.Duration(days) * 24 * time.Hour)
	if itemsSubtotal >= FreeShippingFrom {
		return 0, true, zone, days, eta
	}
	return fee, false, zone, days, eta
}

func HasDeliveryUnits(a *identityv1.Address) bool {
	return adminunits.HasProvince(a.GetProvince()) && a.GetWardCode() != ""
}
