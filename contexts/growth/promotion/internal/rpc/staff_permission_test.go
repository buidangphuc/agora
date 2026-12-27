package rpc_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

const (
	voucherTeam  = "voucher team"
	campaignTeam = "campaign team"
	owner        = "owner"
	sellerCaller = "seller"
	buyerCaller  = "buyer"
	oldScopes    = "old admin scopes"
	serviceAll   = "service with every permission"
	visitor      = "visitor"
)

var (
	voucherPerms  = []string{"voucher.view", "voucher.edit"}
	campaignPerms = []string{"campaign.view", "campaign.edit"}
)

func callerCtx(t *testing.T, who string) context.Context {
	t.Helper()
	all := append(slices.Clone(voucherPerms), campaignPerms...)
	switch who {
	case voucherTeam:
		return authCtx(t, "staff-v", append([]string{"listing.read"}, voucherPerms...)...)
	case campaignTeam:
		return authCtx(t, "staff-c", append([]string{"listing.read"}, campaignPerms...)...)
	case owner:
		return adminCtx(t)
	case sellerCaller:
		return sellerCtx(t)
	case buyerCaller:
		return buyerCtx(t)
	case oldScopes:
		return authCtx(t, "old-1", "admin", "promotion.admin")
	case serviceAll:
		return principalCtx(t, "service-x", "service", all...)
	default:
		return anonCtx(t)
	}
}

type staffCall struct {
	name   string
	allows []string
	call   func(ctx context.Context, r *rig, voucherID, campaignID string) error
}

func createVoucherCall(name string, scope promotionv1.VoucherScope, allows ...string) staffCall {
	return staffCall{name, allows, func(ctx context.Context, r *rig, _, _ string) error {
		_, err := r.vc.CreateVoucher(ctx, platformVoucher("STAFF-NEW", scope))
		return err
	}}
}

func deactivateCall(ctx context.Context, r *rig, v, _ string) error {
	_, err := r.vc.DeactivateVoucher(ctx, &promotionv1.DeactivateVoucherRequest{VoucherId: v})
	return err
}

func updateVoucherCall(ctx context.Context, r *rig, v, _ string) error {
	_, err := r.vc.UpdateVoucher(ctx, &promotionv1.UpdateVoucherRequest{VoucherId: v, Quota: proto.Int64(9)})
	return err
}

func deleteVoucherCall(ctx context.Context, r *rig, _, _ string) error {
	stopped, err := r.vc.GetVoucher(context.WithoutCancel(ctx), &promotionv1.GetVoucherRequest{Code: "STAFF-STOPPED"})
	if err != nil {
		return err
	}
	_, err = r.vc.DeleteVoucher(ctx, &promotionv1.DeleteVoucherRequest{VoucherId: stopped.GetVoucher().GetId()})
	return err
}

func createCampaignCall(ctx context.Context, r *rig, _, _ string) error {
	_, err := r.fc.CreateCampaign(ctx, newCreateReq("l1"))
	return err
}

func cancelCampaignCall(ctx context.Context, r *rig, _, c string) error {
	_, err := r.fc.CancelCampaign(ctx, &promotionv1.CancelCampaignRequest{CampaignId: c})
	return err
}

func updateCampaignCall(ctx context.Context, r *rig, _, c string) error {
	_, err := r.fc.UpdateCampaign(ctx, &promotionv1.UpdateCampaignRequest{
		CampaignId: c, SalePrice: 40000, StockCap: 5,
		StartsAt: timestamppb.New(time.Now().Add(3 * time.Hour)), EndsAt: timestamppb.New(time.Now().Add(4 * time.Hour)),
	})
	return err
}

func staffCalls() []staffCall {
	return []staffCall{
		createVoucherCall("CreateVoucher PLATFORM", promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM, voucherTeam, owner),
		createVoucherCall("CreateVoucher UNSPECIFIED", promotionv1.VoucherScope_VOUCHER_SCOPE_UNSPECIFIED, voucherTeam, owner),
		createVoucherCall("CreateVoucher SHOP", promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP, owner, sellerCaller),
		{"UpdateVoucher", []string{voucherTeam, owner}, updateVoucherCall},
		{"DeactivateVoucher", []string{voucherTeam, owner}, deactivateCall},
		{"DeleteVoucher", []string{voucherTeam, owner}, deleteVoucherCall},
		{"CreateCampaign", []string{campaignTeam, owner, sellerCaller}, createCampaignCall},
		{"ListCampaigns", []string{campaignTeam, owner}, func(ctx context.Context, r *rig, _, _ string) error {
			_, err := r.fc.ListCampaigns(ctx, &promotionv1.ListCampaignsRequest{})
			return err
		}},
		{"UpdateCampaign", []string{campaignTeam, owner}, updateCampaignCall},
		{"CancelCampaign", []string{campaignTeam, owner}, cancelCampaignCall},
	}
}

func seedStaffFixtures(t *testing.T) (*campaignRig, string, string) {
	t.Helper()
	c := newCampaignRig(t)
	v, err := c.vc.CreateVoucher(adminCtx(t), platformVoucher("STAFF-SEED", promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM))
	if err != nil {
		t.Fatalf("seed voucher: %v", err)
	}
	stopped, err := c.vc.CreateVoucher(adminCtx(t), platformVoucher("STAFF-STOPPED", promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM))
	if err != nil {
		t.Fatalf("seed voucher to delete: %v", err)
	}
	if err := deactivateCall(adminCtx(t), c.rig, stopped.GetVoucher().GetId(), ""); err != nil {
		t.Fatalf("stop it: %v", err)
	}
	id := c.seed(t, "l1", time.Hour, 2*time.Hour)
	c.forgetAudit()
	return c, v.GetVoucher().GetId(), id
}

func (c *campaignRig) forgetAudit() {
	c.rec.mu.Lock()
	defer c.rec.mu.Unlock()
	c.rec.events = nil
}

func (c *campaignRig) auditFails(err error) {
	c.rec.mu.Lock()
	defer c.rec.mu.Unlock()
	c.rec.err = err
}

func (c *campaignRig) requireSeedUnchanged(t *testing.T, campaignID string) {
	t.Helper()
	v, err := c.vc.GetVoucher(t.Context(), &promotionv1.GetVoucherRequest{Code: "STAFF-SEED"})
	if err != nil || !v.GetVoucher().GetActive() || v.GetVoucher().GetQuota() != 5 {
		t.Fatalf("seeded voucher changed: %+v %v", v.GetVoucher(), err)
	}
	if st := c.statusOf(t, campaignID); st != promotionv1.CampaignStatus_CAMPAIGN_STATUS_SCHEDULED {
		t.Fatalf("seeded campaign changed: %v", st)
	}
	if _, err := c.vc.GetVoucher(t.Context(), &promotionv1.GetVoucherRequest{Code: "STAFF-NEW"}); code(err) != codes.NotFound {
		t.Fatalf("a voucher was created: %v", err)
	}
}

func TestEveryPromotionRPCByCaller(t *testing.T) {
	callers := []string{voucherTeam, campaignTeam, owner, sellerCaller, buyerCaller, oldScopes, serviceAll, visitor}
	for _, call := range staffCalls() {
		for _, who := range callers {
			t.Run(call.name+"/"+who, func(t *testing.T) {
				c, voucherID, campaignID := seedStaffFixtures(t)
				err := call.call(callerCtx(t, who), c.rig, voucherID, campaignID)
				want := codes.PermissionDenied
				switch {
				case slices.Contains(call.allows, who):
					want = codes.OK
				case who == visitor:
					want = codes.Unauthenticated
				}
				if code(err) != want {
					t.Fatalf("got %v, want %v (err=%v)", code(err), want, err)
				}
				if want != codes.OK {
					c.rec.requireNone(t, "refused call")
					c.requireSeedUnchanged(t, campaignID)
				}
			})
		}
	}
}

func TestEveryStaffMutationIsAudited(t *testing.T) {
	for _, tc := range []struct {
		name, who, actor, action string
		call                     func(context.Context, *rig, string, string) error
	}{
		{"CreateVoucher", voucherTeam, "staff-v", "voucher.platform_create", createVoucherCall("", promotionv1.VoucherScope_VOUCHER_SCOPE_PLATFORM).call},
		{"UpdateVoucher", voucherTeam, "staff-v", "voucher.admin_update", updateVoucherCall},
		{"DeactivateVoucher", voucherTeam, "staff-v", "voucher.admin_deactivate", deactivateCall},
		{"DeleteVoucher", voucherTeam, "staff-v", "voucher.admin_delete", deleteVoucherCall},
		{"CreateCampaign", campaignTeam, "staff-c", "flash_sale.admin_create", createCampaignCall},
		{"UpdateCampaign", campaignTeam, "staff-c", "flash_sale.admin_update", updateCampaignCall},
		{"CancelCampaign", campaignTeam, "staff-c", "flash_sale.admin_cancel", cancelCampaignCall},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, voucherID, campaignID := seedStaffFixtures(t)
			c.auditFails(errors.New("audit down"))
			if err := tc.call(callerCtx(t, tc.who), c.rig, voucherID, campaignID); code(err) != codes.Unavailable {
				t.Fatalf("with audit down: got %v, want Unavailable", err)
			}
			c.requireSeedUnchanged(t, campaignID)
			c.auditFails(nil)
			c.forgetAudit()
			if err := tc.call(callerCtx(t, tc.who), c.rig, voucherID, campaignID); err != nil {
				t.Fatal(err)
			}
			evs := c.rec.got()
			if len(evs) != 1 || evs[0].ActorID != tc.actor || evs[0].Action != tc.action {
				t.Fatalf("want one %s by %s, got %+v", tc.action, tc.actor, evs)
			}
		})
	}
}

func TestARefusedStaffCallChangesAndAuditsNothing(t *testing.T) {
	c, voucherID, campaignID := seedStaffFixtures(t)
	if err := deactivateCall(callerCtx(t, campaignTeam), c.rig, voucherID, campaignID); code(err) != codes.PermissionDenied {
		t.Fatalf("campaign team deactivates a voucher: %v", err)
	}
	if err := cancelCampaignCall(callerCtx(t, voucherTeam), c.rig, voucherID, campaignID); code(err) != codes.PermissionDenied {
		t.Fatalf("voucher team cancels a campaign: %v", err)
	}
	c.rec.requireNone(t, "refused staff calls")
	c.requireSeedUnchanged(t, campaignID)
}

func TestAShopVoucherNeedsSellerRights(t *testing.T) {
	r := startRig(t, rigOpts{})
	_, err := r.vc.CreateVoucher(callerCtx(t, voucherTeam), platformVoucher("STAFF-SHOP", promotionv1.VoucherScope_VOUCHER_SCOPE_SHOP))
	if code(err) != codes.PermissionDenied {
		t.Fatalf("got %v, want PermissionDenied", err)
	}
	if _, err := r.vc.GetVoucher(t.Context(), &promotionv1.GetVoucherRequest{Code: "STAFF-SHOP"}); code(err) != codes.NotFound {
		t.Fatalf("voucher must not exist: %v", err)
	}
}

func TestVoucherEditOpensNoCampaign(t *testing.T) {
	r := startRig(t, rigOpts{})
	if err := createCampaignCall(callerCtx(t, voucherTeam), r, "", ""); code(err) != codes.PermissionDenied {
		t.Fatalf("got %v, want PermissionDenied", err)
	}
}

func TestOldAdminScopesTakeTheSellerPathOfCampaigns(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	ctx := authCtx(t, "old-1", "admin", "promotion.admin", "listing.write")
	if _, err := r.fc.CreateCampaign(ctx, newCreateReq("l2")); code(err) != codes.PermissionDenied {
		t.Fatalf("got %v, want PermissionDenied", err)
	}
	rec.requireNone(t, "old scopes campaign")
}

func TestAdCampaignsKeepTheOldScope(t *testing.T) {
	rec := &recordingAudit{}
	r := startRig(t, rigOpts{audit: rec})
	req := &promotionv1.CreateAdCampaignRequest{ListingId: "l1", Bid: 10, Budget: 100}
	if _, err := r.ads.CreateAdCampaign(authCtx(t, "ops-1", "listing.write", "promotion.admin"), req); err != nil {
		t.Fatalf("promotion.admin: %v", err)
	}
	if evs := rec.got(); len(evs) != 1 || evs[0].Action != "ad_campaign.admin_create" {
		t.Fatalf("want one ad_campaign.admin_create, got %+v", evs)
	}
	staff := authCtx(t, "staff-1", "listing.write", "voucher.edit", "campaign.edit")
	if _, err := r.ads.CreateAdCampaign(staff, req); code(err) != codes.PermissionDenied {
		t.Fatalf("staff permissions: got %v, want PermissionDenied", err)
	}
}
