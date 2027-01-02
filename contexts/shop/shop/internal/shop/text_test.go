package shop_test

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
)

func TestTheShopTextsUseTheSharedCheck(t *testing.T) {
	for name, tc := range map[string]struct {
		check   func(string) (string, error)
		refused error
	}{
		"name":    {shop.Name, shop.ErrNameRefused},
		"tagline": {shop.Tagline, shop.ErrTaglineRefused},
	} {
		if _, err := tc.check("Size 03 04 05 06 07 08"); err != nil {
			t.Errorf("%s: a list of sizes is refused: %v", name, err)
		}
		for _, contact := range []string{"Gọi 0912345678", "shopkhac.com"} {
			if _, err := tc.check(contact); !errors.Is(err, tc.refused) {
				t.Errorf("%s %q: got %v, want %v", name, contact, err, tc.refused)
			}
		}
	}
}
