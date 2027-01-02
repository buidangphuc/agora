package voucher

import (
	"testing"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "promotion", map[string]testkit.FieldLimit{
		"voucher_code":           {Min: MinCodeLength, Max: MaxCodeLength, Unit: "characters"},
		"voucher_per_user_limit": {Max: maxPerUserLimit, Unit: "uses"},
		"voucher_percent":        {Min: 1, Max: maxPercent, Unit: "percent"},
	})
}
