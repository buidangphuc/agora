package shop_test

import (
	"errors"
	"strings"
	"testing"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"

	"github.com/buidangphuc/agora/contexts/shop/shop/internal/shop"
	adminunits "github.com/buidangphuc/agora/contracts/admin-units"
)

const (
	hanoi = identityv1.Province_PROVINCE_HA_NOI
	id    = "0f8fad5b-d9cb-469f-a165-70867728950e"
)

func wardOf(t *testing.T, p identityv1.Province) string {
	t.Helper()
	for code := 1; code < 100000; code++ {
		c := adminCode(code)
		if adminunits.HasWard(p, c) {
			return c
		}
	}
	t.Fatalf("no ward in %v", p)
	return ""
}

func adminCode(n int) string {
	s := "0000" + itoa(n)
	return s[len(s)-5:]
}

func itoa(n int) string {
	d := ""
	for ; n > 0; n /= 10 {
		d = string(rune('0'+n%10)) + d
	}
	return d
}

func TestTheRulesOfAShop(t *testing.T) {
	ward := wardOf(t, hanoi)
	other := wardOf(t, identityv1.Province_PROVINCE_HO_CHI_MINH)

	for _, name := range []string{"A", "Nhà Sách An Nhiên", strings.Repeat("ạ", 80)} {
		if _, err := shop.Name(name); err != nil {
			t.Errorf("Name(%q) = %v, want accepted", name, err)
		}
	}
	for _, name := range []string{"", "   ", strings.Repeat("a", 81), "a\nb", "a\x00"} {
		if _, err := shop.Name(name); !errors.Is(err, shop.ErrInvalid) {
			t.Errorf("Name(%q) = %v, want ErrInvalid", name, err)
		}
	}

	for _, slug := range []string{"abc", "nha-sach-1", strings.Repeat("a", 40)} {
		if err := shop.CheckSlug(slug); err != nil {
			t.Errorf("CheckSlug(%q) = %v, want accepted", slug, err)
		}
	}
	bad := []string{"ab", strings.Repeat("a", 41), "a--b", "-ab", "ab-", "Admin", "a b", "đông", id,
		"admin", "api", "shop", "shops", "new", "edit", "seller", "buyer", "agora", "support", "help", "login", "settings"}
	for _, slug := range bad {
		if err := shop.CheckSlug(slug); !errors.Is(err, shop.ErrInvalid) {
			t.Errorf("CheckSlug(%q) = %v, want ErrInvalid", slug, err)
		}
	}

	if got := shop.DefaultSlug(id); got != "shop-0f8fad5bd9cb" || shop.CheckSlug(got) != nil {
		t.Errorf("DefaultSlug = %q", got)
	}

	if err := shop.CheckPlace(hanoi, ward); err != nil {
		t.Errorf("CheckPlace = %v, want accepted", err)
	}
	for _, c := range []struct {
		p    identityv1.Province
		ward string
	}{{hanoi, other}, {hanoi, ""}, {identityv1.Province_PROVINCE_UNSPECIFIED, ward}} {
		if err := shop.CheckPlace(c.p, c.ward); !errors.Is(err, shop.ErrInvalid) {
			t.Errorf("CheckPlace(%v, %q) = %v, want ErrInvalid", c.p, c.ward, err)
		}
	}

	if _, err := shop.Tagline(""); err != nil {
		t.Errorf("empty tagline: %v", err)
	}
	if _, err := shop.Tagline(strings.Repeat("a", 121)); !errors.Is(err, shop.ErrInvalid) {
		t.Errorf("long tagline = %v", err)
	}
	for _, r := range []string{"", "  ", strings.Repeat("a", 501)} {
		if _, err := shop.Suspension(shop.SuspendOther, r); !errors.Is(err, shop.ErrInvalid) {
			t.Errorf("Suspension(%d chars) = %v, want ErrInvalid", len(r), err)
		}
	}
	if err := shop.CheckBannerKey(id, id+"/a.png"); err != nil {
		t.Errorf("own banner: %v", err)
	}
	if err := shop.CheckBannerKey(id, ""); err != nil {
		t.Errorf("removing the banner: %v", err)
	}
	for _, key := range []string{"other/a.png", id + "a.png", id + "/", id + "/../x.png"} {
		if err := shop.CheckBannerKey(id, key); !errors.Is(err, shop.ErrInvalid) {
			t.Errorf("CheckBannerKey(%q) = %v, want ErrInvalid", key, err)
		}
	}
}

func TestSuspensionWinsOverClosing(t *testing.T) {
	for _, c := range []struct {
		closed, suspended bool
		want              shop.Status
	}{{false, false, shop.StatusActive}, {true, false, shop.StatusClosed}, {false, true, shop.StatusSuspended}, {true, true, shop.StatusSuspended}} {
		s := shop.Shop{ClosedByOwner: c.closed, Suspended: c.suspended}
		if got := s.Status(); got != c.want {
			t.Errorf("Status(closed=%v, suspended=%v) = %v, want %v", c.closed, c.suspended, got, c.want)
		}
	}
}
