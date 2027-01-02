package shop_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheFieldLimitsOfTheFileAreTheLimitsOfTheService(t *testing.T) {
	testkit.CheckFieldLimits(t, "shop", map[string]testkit.FieldLimit{
		"name":         {Max: shop.MaxName, Unit: "characters"},
		"tagline":      {Max: shop.MaxTagline, Unit: "characters"},
		"slug":         {Min: shop.MinSlug, Max: shop.MaxSlug, Unit: "characters"},
		"suspend_note": {Max: shop.MaxSuspendNote, Unit: "characters"},
		"banner_size":  {Max: shop.MaxBannerBytes, Unit: "bytes"},
	})
}
