package order_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func specRegion(code string) int {
	for i, codes := range []string{
		"01 04 08 11 12 14 15 19 20 22 24 25 31 33 37",
		"38 40 42 44 46 48 51 52 56 66 68",
		"75 79 80 82 86 91 92 96",
	} {
		if slices.Contains(strings.Fields(codes), code) {
			return i + 1
		}
	}
	return 0
}

func TestShippingFeeOfEveryProvince(t *testing.T) {
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	s := etaService(t, now)
	provinces := adminunits.Provinces()
	if len(provinces) != 34 {
		t.Fatalf("%d provinces, want 34", len(provinces))
	}
	pairs := map[int64]int{}
	for _, from := range provinces {
		for _, to := range provinces {
			if specRegion(from.Code) == 0 || specRegion(to.Code) == 0 {
				t.Fatalf("no region in the spec for %s or %s", from.Code, to.Code)
			}
			wantFee, wantDays, wantZone := int64(35000), int32(4), orderv1.ShippingZone_SHIPPING_ZONE_OTHER_REGION
			switch {
			case from.Code == to.Code:
				wantFee, wantDays, wantZone = 20000, 2, orderv1.ShippingZone_SHIPPING_ZONE_SAME_PROVINCE
			case specRegion(from.Code) == specRegion(to.Code):
				wantFee, wantDays, wantZone = 30000, 3, orderv1.ShippingZone_SHIPPING_ZONE_SAME_REGION
			}
			fee, free, zone, days, eta := s.CalculateShippingFee(from.Province, to.Province, 499999)
			if fee != wantFee || free || zone != wantZone || days != wantDays || !eta.Equal(now.AddDate(0, 0, int(wantDays))) {
				t.Errorf("%s to %s: %d VND, free %v, %v, %d days, eta %v; want %d in %d days", from.Name, to.Name, fee, free, zone, days, eta, wantFee, wantDays)
			}
			fee, free, zone, days, _ = s.CalculateShippingFee(from.Province, to.Province, 500000)
			if fee != 0 || !free || days != wantDays || zone != wantZone {
				t.Errorf("%s to %s at the free limit: %d VND, free %v, %v, %d days", from.Name, to.Name, fee, free, zone, days)
			}
			pairs[wantFee]++
		}
	}
	if pairs[20000] != 34 || pairs[30000] != 376 || pairs[35000] != 746 {
		t.Errorf("pairs by fee = %v, want 34, 376 and 746", pairs)
	}
}

func TestShippingETASameRegionThreeDays(t *testing.T) {
	now := time.Date(2026, 10, 16, 5, 0, 0, 0, time.UTC)
	fee, _, _, days, at := etaService(t, now).CalculateShippingFee(identityv1.Province_PROVINCE_HA_NOI, identityv1.Province_PROVINCE_HAI_PHONG, 300000)
	if fee != 30000 || days != 3 {
		t.Errorf("fee=%d days=%d, want 30000 and 3", fee, days)
	}
	if want := time.Date(2026, 10, 19, 5, 0, 0, 0, time.UTC); !at.Equal(want) {
		t.Errorf("at=%v want %v", at, want)
	}
}

func TestShippingFeeWithoutAKnownOrigin(t *testing.T) {
	s := etaService(t, time.Date(2026, 10, 16, 5, 0, 0, 0, time.UTC))
	for _, from := range []identityv1.Province{identityv1.Province_PROVINCE_UNSPECIFIED, 2, 99} {
		fee, free, _, days, _ := s.CalculateShippingFee(from, identityv1.Province_PROVINCE_HA_NOI, 200000)
		if fee != 35000 || free || days != 4 {
			t.Errorf("from %d: fee=%d free=%v days=%d, want 35000 and 4", from, fee, free, days)
		}
	}
}
