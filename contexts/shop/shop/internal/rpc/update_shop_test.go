package rpc_test

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func TestAnUpdateChangesOnlyWhatIsSet(t *testing.T) {
	e := newEnv(t)
	before := e.open("seller-1", "an-nhien")
	res, err := e.h.UpdateShop(seller("seller-1"), &shopv1.UpdateShopRequest{ShopId: before.GetShopId(), ExpectedVersion: 1, Tagline: proto.String("Sách cũ")})
	if err != nil {
		t.Fatal(err)
	}
	want := proto.CloneOf(before)
	want.Tagline, want.Version = "Sách cũ", 2
	if !proto.Equal(res.GetShop(), want) {
		t.Errorf("shop = %v, want %v", res.GetShop(), want)
	}
	_, err = e.h.UpdateShop(seller("seller-1"), &shopv1.UpdateShopRequest{ShopId: before.GetShopId(), ExpectedVersion: 1, Tagline: proto.String("x")})
	wantCode(t, err, codes.Aborted)
	_, err = e.h.UpdateShop(seller("seller-1"), &shopv1.UpdateShopRequest{ShopId: before.GetShopId(), ExpectedVersion: 2, WardCode: proto.String(ward)})
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.h.UpdateShop(seller("seller-1"), &shopv1.UpdateShopRequest{ShopId: before.GetShopId(), ExpectedVersion: 2, Theme: shopv1.ShopTheme_SHOP_THEME_UNSPECIFIED.Enum()})
	wantCode(t, err, codes.InvalidArgument)
}

func TestABannerKeyBelongsToTheShop(t *testing.T) {
	e := newEnv(t)
	mine, other := e.open("seller-1", ""), e.open("seller-2", "")
	_, err := e.h.UpdateShop(seller("seller-1"), &shopv1.UpdateShopRequest{ShopId: mine.GetShopId(), ExpectedVersion: 1, BannerKey: proto.String(other.GetShopId() + "/a.png")})
	wantCode(t, err, codes.InvalidArgument)
	res, err := e.h.UpdateShop(seller("seller-1"), &shopv1.UpdateShopRequest{ShopId: mine.GetShopId(), ExpectedVersion: 1, BannerKey: proto.String(mine.GetShopId() + "/a.png")})
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://cdn.example.com/shop-images/" + mine.GetShopId() + "/a.png"; res.GetShop().GetBannerUrl() != want {
		t.Errorf("banner_url = %s, want %s", res.GetShop().GetBannerUrl(), want)
	}
}

func TestABannerKeyHasNoControlCharacter(t *testing.T) {
	// scenario: Change a shop: A control character in the banner key
	e := newEnv(t)
	id := e.open("seller-1", "").GetShopId()
	for name, key := range map[string]string{"nul": id + "/a\x00.png", "newline": id + "/a\n.png", "delete": id + "/a\x7f.png"} {
		t.Run(name, func(t *testing.T) {
			_, err := e.h.UpdateShop(seller("seller-1"), &shopv1.UpdateShopRequest{ShopId: id, ExpectedVersion: 1, BannerKey: &key})
			wantCode(t, err, codes.InvalidArgument)
		})
	}
}
