package order

import (
	"testing"

	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestShippingFeeOfEveryProvince(t *testing.T) {
	inner := map[identityv1.Province]bool{
		identityv1.Province_PROVINCE_HA_NOI:      true,
		identityv1.Province_PROVINCE_HO_CHI_MINH: true,
	}
	provinces := adminunits.Provinces()
	if len(provinces) != 34 {
		t.Fatalf("%d provinces, want 34", len(provinces))
	}
	for _, p := range provinces {
		wantFee, wantDays := int64(35000), int32(4)
		if inner[p.Province] {
			wantFee, wantDays = 20000, 2
		}
		if fee, days := provinceRate(p.Province); fee != wantFee || days != wantDays {
			t.Errorf("%s: %d VND in %d days, want %d in %d", p.Name, fee, days, wantFee, wantDays)
		}
	}
}
