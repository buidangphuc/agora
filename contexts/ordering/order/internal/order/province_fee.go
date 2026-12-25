package order

import identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"

func provinceRate(p identityv1.Province) (fee int64, days int32) {
	switch p {
	case identityv1.Province_PROVINCE_HA_NOI, identityv1.Province_PROVINCE_HO_CHI_MINH:
		return 20000, 2
	default:
		return 35000, 4
	}
}
