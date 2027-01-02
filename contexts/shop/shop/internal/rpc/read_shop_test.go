package rpc_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func reads(t *testing.T, e *env, ctx context.Context, s *shopv1.Shop) []*shopv1.Shop {
	t.Helper()
	var got []*shopv1.Shop
	for _, req := range []*shopv1.GetShopRequest{
		{By: &shopv1.GetShopRequest_ShopId{ShopId: s.GetShopId()}},
		{By: &shopv1.GetShopRequest_Slug{Slug: s.GetSlug()}},
		{By: &shopv1.GetShopRequest_OwnerId{OwnerId: s.GetOwnerId()}},
	} {
		res, err := e.h.GetShop(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, res.GetShop())
	}
	return got
}

func TestAVisitorSeesNoWard(t *testing.T) {
	e := newEnv(t)
	s := e.open("seller-1", "an-nhien")
	if _, err := e.suspend(s.GetShopId(), true, "hàng giả"); err != nil {
		t.Fatal(err)
	}
	got := reads(t, e, visitor(), s)
	for _, g := range got {
		if !proto.Equal(g, got[0]) || g.GetWardCode() != "" || g.GetSuspendReason() != "" || g.GetStatus() != shopv1.ShopStatus_SHOP_STATUS_SUSPENDED {
			t.Errorf("a visitor reads %v", g)
		}
	}
	_, err := e.h.GetShop(visitor(), &shopv1.GetShopRequest{})
	wantCode(t, err, codes.InvalidArgument)
	_, err = e.h.GetShop(visitor(), &shopv1.GetShopRequest{By: &shopv1.GetShopRequest_Slug{Slug: "khong-co"}})
	wantCode(t, err, codes.NotFound)
}

func TestTheOwnerAndStaffSeeTheWard(t *testing.T) {
	e := newEnv(t)
	s := e.open("seller-1", "an-nhien")
	if _, err := e.suspend(s.GetShopId(), true, "hàng giả"); err != nil {
		t.Fatal(err)
	}
	staffCtx := staff("shop.view")
	for _, ctx := range []context.Context{seller("seller-1"), staffCtx} {
		for _, g := range reads(t, e, ctx, s) {
			note := ""
			if ctx == staffCtx {
				note = "hàng giả"
			}
			if g.GetWardCode() != ward || g.GetSuspendReason() != note ||
				g.GetSuspendReasonCode() == shopv1.ShopSuspensionReason_SHOP_SUSPENSION_REASON_UNSPECIFIED {
				t.Errorf("reads %v", g)
			}
		}
	}
	mine, err := e.h.ListMyShops(seller("seller-1"), &shopv1.ListMyShopsRequest{})
	if err != nil || len(mine.GetShops()) != 1 || mine.GetShops()[0].GetWardCode() != ward {
		t.Errorf("my shops = %v, %v", mine, err)
	}
	if err == nil && len(mine.GetShops()) == 1 && mine.GetShops()[0].GetSuspendReason() != "" {
		t.Errorf("the owner reads the note %q", mine.GetShops()[0].GetSuspendReason())
	}
	none, err := e.h.ListMyShops(seller("seller-2"), &shopv1.ListMyShopsRequest{})
	if err != nil || len(none.GetShops()) != 0 {
		t.Errorf("shops of a seller without one = %v, %v", none, err)
	}
}

func TestABatchHasALimit(t *testing.T) {
	e := newEnv(t)
	var ids []string
	for range 97 {
		ids = append(ids, e.open("seller-"+uuid.NewString(), "").GetShopId())
	}
	for range 3 {
		ids = append(ids, uuid.NewString())
	}
	res, err := e.h.BatchGetShops(visitor(), &shopv1.BatchGetShopsRequest{ShopIds: ids[:99], OwnerIds: ids[99:]})
	if err != nil || len(res.GetShops()) != 97 {
		t.Fatalf("rows = %d, %v, want 97", len(res.GetShops()), err)
	}
	_, err = e.h.BatchGetShops(visitor(), &shopv1.BatchGetShopsRequest{ShopIds: ids, OwnerIds: []string{"one-more"}})
	wantCode(t, err, codes.InvalidArgument)
}

func TestTheStaffListFilters(t *testing.T) {
	e := newEnv(t)
	first := e.open("seller-1", "an-nhien")
	second := e.open("seller-2", "binh-an")
	if _, err := e.suspend(second.GetShopId(), true, "hàng giả"); err != nil {
		t.Fatal(err)
	}
	list := func(req *shopv1.ListShopsForStaffRequest) []string {
		t.Helper()
		res, err := e.h.ListShopsForStaff(staff("shop.view"), req)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, s := range res.GetShops() {
			ids = append(ids, s.GetShopId())
		}
		return ids
	}
	if got := list(&shopv1.ListShopsForStaffRequest{Query: "AN-NHIEN"}); len(got) != 1 || got[0] != first.GetShopId() {
		t.Errorf("by slug = %v", got)
	}
	if got := list(&shopv1.ListShopsForStaffRequest{Query: "nhà sách"}); len(got) != 2 || got[0] != second.GetShopId() {
		t.Errorf("by name, newest first = %v", got)
	}
	if got := list(&shopv1.ListShopsForStaffRequest{Status: shopv1.ShopStatus_SHOP_STATUS_SUSPENDED}); len(got) != 1 || got[0] != second.GetShopId() {
		t.Errorf("by status = %v", got)
	}
	if got := list(&shopv1.ListShopsForStaffRequest{OwnerId: "seller-1"}); len(got) != 1 || got[0] != first.GetShopId() {
		t.Errorf("by owner = %v", got)
	}
	page, err := e.h.ListShopsForStaff(staff("shop.view"), &shopv1.ListShopsForStaffRequest{Page: &commonv1.PageRequest{PageSize: 1}})
	if err != nil || len(page.GetShops()) != 1 || page.GetPage().GetNextCursor() == "" {
		t.Fatalf("first page = %v, %v", page, err)
	}
	next := list(&shopv1.ListShopsForStaffRequest{Page: &commonv1.PageRequest{PageSize: 1, Cursor: page.GetPage().GetNextCursor()}})
	if len(next) != 1 || next[0] != first.GetShopId() {
		t.Errorf("second page = %v", next)
	}
	_, err = e.h.ListShopsForStaff(staff("shop.view"), &shopv1.ListShopsForStaffRequest{Page: &commonv1.PageRequest{Cursor: "wrong"}})
	wantCode(t, err, codes.InvalidArgument)
}

func TestANulCharacterIsAnInvalidArgument(t *testing.T) {
	// scenario: Read a shop: A NUL character
	e := newEnv(t)
	_, err := e.h.GetShop(visitor(), &shopv1.GetShopRequest{By: &shopv1.GetShopRequest_Slug{Slug: "an\x00nhien"}})
	wantCode(t, err, codes.InvalidArgument)
	for name, req := range map[string]*shopv1.BatchGetShopsRequest{
		"shop id":  {ShopIds: []string{"a\x00b"}},
		"owner id": {OwnerIds: []string{"a\x00b"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := e.h.BatchGetShops(visitor(), req)
			wantCode(t, err, codes.InvalidArgument)
		})
	}
}
