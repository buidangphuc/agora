package order_test

import (
	"testing"
	"time"

	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestShippingFeeOfEveryProvince(t *testing.T) {
	inner := map[identityv1.Province]bool{
		identityv1.Province_PROVINCE_HA_NOI:      true,
		identityv1.Province_PROVINCE_HO_CHI_MINH: true,
	}
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	s := etaService(t, now)
	provinces := adminunits.Provinces()
	if len(provinces) != 34 {
		t.Fatalf("%d provinces, want 34", len(provinces))
	}
	for _, p := range provinces {
		wantFee, wantDays := int64(35000), int32(4)
		if inner[p.Province] {
			wantFee, wantDays = 20000, 2
		}
		fee, free, _, days, eta := s.CalculateShippingFee(p.Province, 499999)
		if fee != wantFee || free || days != wantDays || !eta.Equal(now.AddDate(0, 0, int(wantDays))) {
			t.Errorf("%s: %d VND, free %v, %d days, eta %v; want %d in %d days", p.Name, fee, free, days, eta, wantFee, wantDays)
		}
		if fee, free, _, days, _ := s.CalculateShippingFee(p.Province, 500000); fee != 0 || !free || days != wantDays {
			t.Errorf("%s at the free limit: %d VND, free %v, %d days", p.Name, fee, free, days)
		}
	}
}
