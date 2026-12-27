package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

const (
	ok    = codes.OK
	unau  = codes.Unauthenticated
	deny  = codes.PermissionDenied
	owner = "seller-1"
)

func callers() []context.Context {
	return []context.Context{
		visitor(),
		as(auth.TypeUser, "buyer-1", "shop.read"),
		seller(owner),
		seller("seller-2"),
		as(auth.TypeUser, owner, "shop.read"),
		staff(),
		staff("shop.view"),
		staff("shop.view", "shop.suspend"),
		as(auth.TypeUser, "admin-1", "admin", "shop.read", "shop.write"),
		as(auth.TypeService, "service-listing", "shop.read", "shop.import"),
		as(auth.TypeService, "service-listing", "shop.read"),
		as(auth.TypeService, "service-order", "shop.read", "shop.import"),
		as(auth.TypeUser, "labeler-1", "eval.label"),
	}
}

var callerNames = []string{"visitor", "buyer", "owner", "other seller", "restricted seller", "staff", "staff with view",
	"staff with suspend", "admin", "listing with import", "listing without import", "another service",
	"token without shop scopes"}

func TestWhoMayCallWhat(t *testing.T) {
	e := newEnv(t)
	writes := []codes.Code{unau, deny, ok, deny, deny, deny, deny, deny, deny, deny, deny, deny, deny}
	reading := []codes.Code{unau, ok, ok, ok, ok, ok, ok, ok, ok, deny, deny, deny, deny}
	anyReader := []codes.Code{ok, ok, ok, ok, ok, ok, ok, ok, ok, ok, ok, ok, deny}
	rpcs := []struct {
		name string
		want []codes.Code
		call func(context.Context, string) error
	}{
		{"CreateShop", []codes.Code{unau, deny, ok, ok, deny, deny, deny, deny, ok, deny, deny, deny, deny},
			func(ctx context.Context, _ string) error {
				_, err := e.h.CreateShop(ctx, &shopv1.CreateShopRequest{Name: "Mới", Province: ha, WardCode: ward})
				return err
			}},
		{"UpdateShop", writes, func(ctx context.Context, id string) error {
			_, err := e.h.UpdateShop(ctx, &shopv1.UpdateShopRequest{ShopId: id, ExpectedVersion: 1, Tagline: proto.String("x")})
			return err
		}},
		{"CloseShop", writes, func(ctx context.Context, id string) error {
			_, err := e.h.CloseShop(ctx, &shopv1.CloseShopRequest{ShopId: id})
			return err
		}},
		{"ReopenShop", writes, func(ctx context.Context, id string) error {
			_, err := e.h.ReopenShop(ctx, &shopv1.ReopenShopRequest{ShopId: id})
			return err
		}},
		{"GetShopImageUploadUrl", writes, func(ctx context.Context, id string) error {
			_, err := e.h.GetShopImageUploadUrl(ctx, &shopv1.GetShopImageUploadUrlRequest{ShopId: id, ContentType: "image/png", SizeBytes: 1})
			return err
		}},
		{"GetShop", anyReader, func(ctx context.Context, id string) error {
			_, err := e.h.GetShop(ctx, &shopv1.GetShopRequest{By: &shopv1.GetShopRequest_ShopId{ShopId: id}})
			return err
		}},
		{"BatchGetShops", anyReader, func(ctx context.Context, id string) error {
			_, err := e.h.BatchGetShops(ctx, &shopv1.BatchGetShopsRequest{ShopIds: []string{id}})
			return err
		}},
		{"ListMyShops", reading, func(ctx context.Context, _ string) error {
			_, err := e.h.ListMyShops(ctx, &shopv1.ListMyShopsRequest{})
			return err
		}},
		{"ListShopsForStaff", []codes.Code{unau, deny, deny, deny, deny, deny, ok, ok, deny, deny, deny, deny, deny},
			func(ctx context.Context, _ string) error {
				_, err := e.h.ListShopsForStaff(ctx, &shopv1.ListShopsForStaffRequest{})
				return err
			}},
		{"SetShopSuspension", []codes.Code{unau, deny, deny, deny, deny, deny, deny, ok, deny, deny, deny, deny, deny},
			func(ctx context.Context, id string) error {
				_, err := e.h.SetShopSuspension(ctx, &shopv1.SetShopSuspensionRequest{ShopId: id, Suspended: true, Reason: "r"})
				return err
			}},
		{"ImportShop", []codes.Code{unau, deny, deny, deny, deny, deny, deny, deny, deny, ok, deny, deny, deny},
			func(ctx context.Context, _ string) error {
				_, err := e.h.ImportShop(ctx, imported("seller-9", ""))
				return err
			}},
	}
	if n := len(shopv1.ShopService_ServiceDesc.Methods); n != len(rpcs) {
		t.Fatalf("the table has %d RPCs, the service %d", len(rpcs), n)
	}
	for _, r := range rpcs {
		for i, ctx := range callers() {
			if _, err := e.pool.Exec(context.Background(), "DELETE FROM shops"); err != nil {
				t.Fatal(err)
			}
			id := e.open(owner, "").GetShopId()
			t.Run(r.name+"/"+callerNames[i], func(t *testing.T) { wantCode(t, r.call(ctx, id), r.want[i]) })
		}
	}
}

func TestOnlyTheOwnerManagesAShop(t *testing.T) {
	e := newEnv(t)
	id := e.open(owner, "").GetShopId()
	for _, ctx := range []context.Context{seller("seller-2"), as(auth.TypeService, owner, "shop.write")} {
		_, err := e.h.UpdateShop(ctx, &shopv1.UpdateShopRequest{ShopId: id, ExpectedVersion: 1, Tagline: proto.String("x")})
		wantCode(t, err, deny)
		_, err = e.h.CloseShop(ctx, &shopv1.CloseShopRequest{ShopId: id})
		wantCode(t, err, deny)
		_, err = e.h.ReopenShop(ctx, &shopv1.ReopenShopRequest{ShopId: id})
		wantCode(t, err, deny)
		_, err = e.h.GetShopImageUploadUrl(ctx, &shopv1.GetShopImageUploadUrlRequest{ShopId: id, ContentType: "image/png", SizeBytes: 1})
		wantCode(t, err, deny)
	}
	_, err := e.h.CloseShop(seller(owner), &shopv1.CloseShopRequest{ShopId: "no-such-shop"})
	wantCode(t, err, codes.NotFound)
	if n := e.count("shops WHERE version = 1"); n != 1 {
		t.Errorf("the shop was changed")
	}
}

func TestOnlyStaffWithThePermissionSuspend(t *testing.T) {
	e := newEnv(t)
	id := e.open(owner, "").GetShopId()
	for _, ctx := range []context.Context{
		seller(owner),
		staff("voucher.view", "voucher.edit"),
		as(auth.TypeUser, "admin-1", "admin", "shop.read", "shop.write"),
		as(auth.TypeService, "service-x", "shop.suspend"),
	} {
		_, err := e.h.SetShopSuspension(ctx, &shopv1.SetShopSuspensionRequest{ShopId: id, Suspended: true, Reason: "r"})
		wantCode(t, err, deny)
	}
	if n := e.count("shops WHERE suspended"); n != 0 || len(e.audit.events) != 0 {
		t.Errorf("suspended = %d, audit = %d", n, len(e.audit.events))
	}
}

func TestOnlyListingImports(t *testing.T) {
	e := newEnv(t)
	for _, ctx := range []context.Context{
		as(auth.TypeUser, "admin-1", "admin", "shop.read", "shop.write", "shop.import"),
		as(auth.TypeService, "service-order", "shop.import"),
	} {
		_, err := e.h.ImportShop(ctx, imported("seller-1", ""))
		wantCode(t, err, deny)
	}
	if _, err := e.h.ImportShop(listing(), imported("seller-1", "")); err != nil {
		t.Fatal(err)
	}
}
