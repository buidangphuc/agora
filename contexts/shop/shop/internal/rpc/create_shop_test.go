package rpc_test

import (
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func TestASellerOpensAShop(t *testing.T) {
	e := newEnv(t)
	req := &shopv1.CreateShopRequest{Name: "Nhà Sách An Nhiên", Province: ha, WardCode: ward}
	res, err := e.h.CreateShop(seller("seller-1"), req)
	if err != nil {
		t.Fatal(err)
	}
	s := res.GetShop()
	if !res.GetCreated() || s.GetStatus() != shopv1.ShopStatus_SHOP_STATUS_ACTIVE || s.GetVersion() != 1 || s.GetShopId() == "seller-1" {
		t.Errorf("shop = %v, created %v", s, res.GetCreated())
	}
	if want := "shop-" + strings.ReplaceAll(s.GetShopId(), "-", "")[:12]; s.GetSlug() != want {
		t.Errorf("slug = %s, want %s", s.GetSlug(), want)
	}
	if s.GetWardCode() != ward || s.GetTheme() != shopv1.ShopTheme_SHOP_THEME_DEFAULT || s.GetBannerUrl() != "" {
		t.Errorf("shop = %v", s)
	}
	again, err := e.h.CreateShop(seller("seller-1"), req)
	if err != nil || again.GetCreated() || again.GetShop().GetShopId() != s.GetShopId() {
		t.Errorf("repeat = %v, %v", again, err)
	}
	if n := e.count("outbox_events WHERE event_type = 'platform.shop.v1.ShopChanged'"); n != 1 {
		t.Errorf("ShopChanged = %d, want 1", n)
	}
}

func TestASlugIsTakenOnce(t *testing.T) {
	e := newEnv(t)
	e.open("seller-1", "an-nhien")
	_, err := e.h.CreateShop(seller("seller-2"), &shopv1.CreateShopRequest{Name: "Khác", Slug: "an-nhien", Province: ha, WardCode: ward})
	wantCode(t, err, codes.AlreadyExists)
	_, err = e.h.CreateShop(seller("seller-2"), &shopv1.CreateShopRequest{Name: "Khác", Slug: "Admin", Province: ha, WardCode: ward})
	wantCode(t, err, codes.InvalidArgument)
	if n := e.count("shops"); n != 1 {
		t.Errorf("shops = %d, want 1", n)
	}
}
