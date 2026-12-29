package rpc

import (
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func TestTheShopFilterIsAllowedAndOpensNoDrafts(t *testing.T) {
	me := auth.Principal{ID: "seller-1", Type: auth.TypeUser}
	got, err := effectiveFilters(me, map[string]string{"shop_id": "shop-a"})
	if err != nil || got["shop_id"] != "shop-a" {
		t.Fatalf("filters = %v, err = %v", got, err)
	}
	for _, filters := range []map[string]string{
		{"status": "draft", "shop_id": "shop-of-seller-2"},
		{"status": "draft", "shop_id": "shop-of-seller-2", "seller_id": "seller-2"},
	} {
		if _, err := effectiveFilters(me, filters); status.Code(err) != codes.PermissionDenied {
			t.Errorf("%v: code = %v, want PermissionDenied", filters, status.Code(err))
		}
	}
}
