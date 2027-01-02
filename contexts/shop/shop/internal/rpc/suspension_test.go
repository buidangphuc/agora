package rpc_test

import (
	"maps"
	"testing"

	"google.golang.org/grpc/codes"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
)

func TestReopeningDoesNotLiftASuspension(t *testing.T) {
	e := newEnv(t)
	id := e.open("seller-1", "").GetShopId()
	want := func(got *shopv1.Shop, err error, status shopv1.ShopStatus) {
		t.Helper()
		if err != nil || got.GetStatus() != status {
			t.Errorf("status = %v, %v, want %v", got.GetStatus(), err, status)
		}
	}
	got, err := e.suspend(id, true, "hàng giả")
	want(got, err, shopv1.ShopStatus_SHOP_STATUS_SUSPENDED)
	closed, err := e.h.CloseShop(seller("seller-1"), &shopv1.CloseShopRequest{ShopId: id})
	want(closed.GetShop(), err, shopv1.ShopStatus_SHOP_STATUS_SUSPENDED)
	opened, err := e.h.ReopenShop(seller("seller-1"), &shopv1.ReopenShopRequest{ShopId: id})
	want(opened.GetShop(), err, shopv1.ShopStatus_SHOP_STATUS_SUSPENDED)
	got, err = e.suspend(id, false, "ignored")
	want(got, err, shopv1.ShopStatus_SHOP_STATUS_ACTIVE)
	if got.GetSuspendReason() != "" {
		t.Errorf("reason after the lift = %q", got.GetSuspendReason())
	}
	before := got.GetVersion()
	got, err = e.suspend(id, false, "")
	want(got, err, shopv1.ShopStatus_SHOP_STATUS_ACTIVE)
	if got.GetVersion() != before {
		t.Errorf("a repeat changed the version to %d", got.GetVersion())
	}
	if len(e.audit.events) != 3 {
		t.Fatalf("audit entries = %d, want 3", len(e.audit.events))
	}
	ev := e.audit.events[0]
	if ev.ActorID != "staff-1" || ev.Action != "shop.set_suspension" || ev.TargetType != "shop" || ev.TargetID != id ||
		!maps.Equal(ev.Metadata, map[string]string{"suspended": "true", "reason_code": "other", "reason_length": "8"}) {
		t.Errorf("audit entry = %+v", ev)
	}
}

func TestASuspensionWithoutAuditIsRefused(t *testing.T) {
	e := newEnv(t)
	id := e.open("seller-1", "").GetShopId()
	_, err := e.suspend(id, true, "")
	wantCode(t, err, codes.InvalidArgument)
	e.audit.down = true
	_, err = e.suspend(id, true, "hàng giả")
	wantCode(t, err, codes.Unavailable)
	if n := e.count("shops WHERE suspended OR version <> 1"); n != 0 {
		t.Errorf("the shop changed without an audit entry")
	}
	if n := e.count("outbox_events"); n != 1 {
		t.Errorf("events = %d, want 1", n)
	}
}
