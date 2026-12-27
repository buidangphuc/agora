package rpc_test

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/grpc/codes"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func bareAdminCtx(t *testing.T) context.Context {
	t.Helper()
	return authCtx(t, "admin-2", "listing.read", "listing.write", "admin", "order.admin")
}

func adminMarkerOnlyCtx(t *testing.T) context.Context {
	t.Helper()
	return authCtx(t, "admin-3", "admin")
}

func promotionAdminOnlyCtx(t *testing.T) context.Context {
	t.Helper()
	return authCtx(t, "ops-1", "listing.write", "promotion.admin")
}

func TestShopVoucherBareAdminTakesSellerPath(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	resp, err := r.vc.CreateVoucher(bareAdminCtx(t), platformVoucher("PAS-SHOP", promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP))
	if err != nil {
		t.Fatalf("bare admin shop voucher: %v", err)
	}
	if got := resp.GetVoucher().GetSellerId(); got != "admin-2" {
		t.Fatalf("seller_id = %q, want the caller's id", got)
	}
	rec.requireNone(t, "bare admin shop voucher")
}

func TestShopVoucherBareAdminIgnoresAuditOutage(t *testing.T) {
	rec := &recordingAudit{err: errors.New("audit down")}
	r := startRig(t, rigOpts{audit: rec})
	if _, err := r.vc.CreateVoucher(bareAdminCtx(t), platformVoucher("PAS-SHOP-DOWN", promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP)); err != nil {
		t.Fatalf("bare admin shop voucher with audit down: %v", err)
	}
	rec.requireNone(t, "bare admin shop voucher with audit down")
}

func TestShopVoucherAdminMarkerOnlyDenied(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	_, err := r.vc.CreateVoucher(adminMarkerOnlyCtx(t), platformVoucher("PAS-SHOP-X", promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP))
	if code(err) != codes.PermissionDenied {
		t.Fatalf("got %v, want PermissionDenied (err=%v)", code(err), err)
	}
	rec.requireNone(t, "admin marker only shop voucher")
	if _, err := r.vc.GetVoucher(t.Context(), &promotionv1.GetVoucherRequest{Code: "PAS-SHOP-X"}); code(err) != codes.NotFound {
		t.Fatalf("voucher must not exist: %v", err)
	}
}

func TestShopVoucherOfAVoucherEditorIsAudited(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	ctx := authCtx(t, "ops-1", "listing.write", "voucher.edit")
	if _, err := r.vc.CreateVoucher(ctx, platformVoucher("PAS-SHOP-PA", promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP)); err != nil {
		t.Fatalf("voucher.edit shop voucher: %v", err)
	}
	evs := rec.got()
	if len(evs) != 1 || evs[0].Action != "voucher.admin_create" || evs[0].ActorID != "ops-1" {
		t.Fatalf("want one voucher.admin_create by ops-1, got %+v", evs)
	}
}

func TestCreateCampaignBareAdminTakesSellerPath(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	_, err := r.fc.CreateCampaign(bareAdminCtx(t), newCreateReq("l1"))
	if code(err) != codes.PermissionDenied {
		t.Fatalf("foreign listing: got %v, want PermissionDenied (err=%v)", code(err), err)
	}
	rec.requireNone(t, "bare admin foreign campaign")
	resp, err := r.fc.ListCampaigns(adminCtx(t), &promotionv1.ListCampaignsRequest{})
	if err != nil || len(resp.GetCampaigns()) != 0 {
		t.Fatalf("no campaign may exist: %v %v", resp.GetCampaigns(), err)
	}
}

func TestCreateCampaignBareAdminOwnListingNeedsNoIdempotencyKey(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec, listings: ownedListings{"l9": "admin-2"}})
	req := newCreateReq("l9")
	req.IdempotencyKey = ""
	if _, err := r.fc.CreateCampaign(bareAdminCtx(t), req); err != nil {
		t.Fatalf("bare admin own listing: %v", err)
	}
	rec.requireNone(t, "bare admin own-listing campaign")
}

func TestCreateCampaignAdminMarkerOnlyDenied(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	if _, err := r.fc.CreateCampaign(adminMarkerOnlyCtx(t), newCreateReq("l1")); code(err) != codes.PermissionDenied {
		t.Fatalf("got %v, want PermissionDenied (err=%v)", code(err), err)
	}
	rec.requireNone(t, "admin marker only campaign")
}

func TestCreateAdCampaignBareAdminTakesSellerPath(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	_, err := r.ads.CreateAdCampaign(bareAdminCtx(t), &promotionv1.CreateAdCampaignRequest{ListingId: "l1", Bid: 10, Budget: 100})
	if code(err) != codes.PermissionDenied {
		t.Fatalf("foreign listing: got %v, want PermissionDenied (err=%v)", code(err), err)
	}
	rec.requireNone(t, "bare admin foreign ad campaign")
}

func TestCreateAdCampaignPromotionAdminAudited(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	if _, err := r.ads.CreateAdCampaign(promotionAdminOnlyCtx(t), &promotionv1.CreateAdCampaignRequest{ListingId: "l1", Bid: 10, Budget: 100}); err != nil {
		t.Fatalf("promotion.admin ad campaign: %v", err)
	}
	evs := rec.got()
	if len(evs) != 1 || evs[0].Action != "ad_campaign.admin_create" || evs[0].ActorID != "ops-1" {
		t.Fatalf("want one ad_campaign.admin_create by ops-1, got %+v", evs)
	}
}
