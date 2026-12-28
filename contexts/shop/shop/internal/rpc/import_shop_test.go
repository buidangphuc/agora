package rpc_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func imported(owner, slug string) *shopv1.ImportShopRequest {
	return &shopv1.ImportShopRequest{OwnerId: owner, Name: "Cửa hàng cũ", Slug: slug, Province: ha, WardCode: ward}
}

func TestAnImportCanBeRepeated(t *testing.T) {
	e := newEnv(t)
	first, err := e.h.ImportShop(listing(), imported("seller-1", "cua-hang"))
	if err != nil || !first.GetCreated() {
		t.Fatalf("first = %v, %v", first, err)
	}
	second, err := e.h.ImportShop(listing(), imported("seller-1", "cua-hang"))
	if err != nil || second.GetCreated() || second.GetShop().GetShopId() != first.GetShop().GetShopId() {
		t.Errorf("second = %v, %v", second, err)
	}
	if first.GetShop().GetWardCode() != "" {
		t.Errorf("a service reads the ward")
	}
	if n := e.count("shops"); n != 1 {
		t.Errorf("shops = %d, want 1", n)
	}
	if err := e.store.Erase(context.Background(), "evt-1", "seller-2"); err != nil {
		t.Fatal(err)
	}
	_, err = e.h.ImportShop(listing(), imported("seller-2", ""))
	wantCode(t, err, codes.PermissionDenied)
}

func TestAnImportRepairsTheSlug(t *testing.T) {
	e := newEnv(t)
	e.open("seller-1", "taken")
	for owner, slug := range map[string]string{"seller-2": "Admin", "seller-3": "taken"} {
		res, err := e.h.ImportShop(listing(), imported(owner, slug))
		if err != nil {
			t.Fatal(err)
		}
		if s := res.GetShop(); s.GetSlug() != "shop-"+strings.ReplaceAll(s.GetShopId(), "-", "")[:12] {
			t.Errorf("slug for %q = %s", slug, s.GetSlug())
		}
	}
}
