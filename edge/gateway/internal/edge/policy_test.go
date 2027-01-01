package edge

import (
	"sort"
	"strings"
	"testing"

	"connectrpc.com/connect"

	"github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1/analyticsv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/audit/v1/auditv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1/engagementv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1/evalv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1/identityv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1/listingv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1/logisticsv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/order/v1/orderv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1/paymentv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1/promotionv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1/referralv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1/shopv1connect"
	"github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1/verificationv1connect"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestOnlyAdminsCanReadTheChannelFunnel_PolicyEntry(t *testing.T) {
	if got := adminProcedures[analyticsv1connect.AnalyticsQueryServiceGetChannelFunnelProcedure]; got != staffperm.InsightView {
		t.Fatalf("GetChannelFunnel scope = %q, want %q", got, staffperm.InsightView)
	}
}

// The admin policy set is pinned: changing it is a spec change.
// Scenario: User enforcement edge: Admin policy set is pinned.
// Scenario: Dispute edge: The admin procedure set is pinned.
func TestAdminProceduresPinnedSet(t *testing.T) {
	want := []string{
		analyticsv1connect.AnalyticsQueryServiceGetTrackingQualityReportProcedure,
		analyticsv1connect.AnalyticsQueryServiceGetRecommendationPerformanceProcedure,
		analyticsv1connect.AnalyticsQueryServiceGetSearchPerformanceProcedure,
		analyticsv1connect.AnalyticsQueryServiceGetChannelFunnelProcedure,     // Only admins can read the channel funnel
		analyticsv1connect.AnalyticsQueryServiceGetRetentionCohortsProcedure,  // analytics-experiment-reports
		analyticsv1connect.AnalyticsQueryServiceGetExperimentReadoutProcedure, // analytics-experiment-reports
		analyticsv1connect.AnalyticsQueryServiceGetAiSurfaceReportProcedure,   // analytics-experiment-reports
		auditv1connect.AuditServiceQueryAuditLogProcedure,
		engagementv1connect.EngagementServiceResolveDisputeProcedure,
		engagementv1connect.EngagementServiceListDisputesProcedure, // engagement-dispute-escalation
		engagementv1connect.EngagementServiceHideReviewProcedure,
		engagementv1connect.EngagementServiceUnhideReviewProcedure,
		engagementv1connect.EngagementServiceListHiddenReviewsProcedure,
		engagementv1connect.EngagementServiceListReportsProcedure,   // listing reports
		engagementv1connect.EngagementServiceResolveReportProcedure, // listing reports
		logisticsv1connect.LogisticsServiceListParcelsProcedure,
		logisticsv1connect.LogisticsServiceGetParcelProcedure,
		logisticsv1connect.LogisticsServiceGetParcelStatsProcedure,
		logisticsv1connect.LogisticsServiceMoveParcelProcedure,
		logisticsv1connect.LogisticsServiceMoveParcelsProcedure,
		orderv1connect.OrderServiceForceFailSagaProcedure,
		orderv1connect.OrderServiceListSellerCodFlagsProcedure,
		orderv1connect.OrderServiceResolveSellerCodFlagProcedure,
		orderv1connect.OrderServiceListOrdersForStaffProcedure,  // order-team-rights
		orderv1connect.OrderServiceListReturnsForStaffProcedure, // order-team-rights
		orderv1connect.OrderServiceCloseCashClaimProcedure,
		orderv1connect.OrderServiceCloseDisputeHoldProcedure,
		orderv1connect.OrderServiceGetDeliveryDetailsProcedure,
		orderv1connect.OrderServiceRetryUndoBookingProcedure,
		paymentv1connect.PaymentServiceListPayoutsProcedure,
		paymentv1connect.PaymentServiceResolvePayoutProcedure,
		paymentv1connect.PaymentServiceListProviderRefundsProcedure,
		paymentv1connect.PaymentServiceResolveProviderRefundProcedure,
		paymentv1connect.PaymentServiceCreateAdjustmentProcedure,
		paymentv1connect.PaymentServiceListAdjustmentsProcedure,
		paymentv1connect.PaymentServiceListReconciliationItemsProcedure,
		paymentv1connect.PaymentServiceListSellerDebtsProcedure,
		verificationv1connect.VerificationServiceReviewKycProcedure,
		verificationv1connect.VerificationServiceListKycSubmissionsProcedure, // verification-kyc-documents
		verificationv1connect.VerificationServiceGetKycDocumentUrlProcedure,  // verification-kyc-documents
		listingv1connect.ListingServiceModerateListingProcedure,
		listingv1connect.ListingServiceListModerationQueueProcedure,
		identityv1connect.AccountAdminServiceListUsersProcedure,
		identityv1connect.AccountAdminServiceSetUserStatusProcedure,
		identityv1connect.AccountAdminServiceCreateLabelerProcedure,
		identityv1connect.AccountAdminServiceGetAccountStatsProcedure,
		identityv1connect.StaffServiceCreateStaffProcedure,
		identityv1connect.StaffServiceListStaffProcedure,
		identityv1connect.StaffServiceSetStaffGroupsProcedure,
		identityv1connect.StaffServiceCreateStaffGroupProcedure,
		identityv1connect.StaffServiceListStaffGroupsProcedure,
		identityv1connect.StaffServiceGetStaffProcedure,
		identityv1connect.StaffServiceUpdateStaffGroupProcedure,
		identityv1connect.StaffServiceArchiveStaffGroupProcedure,
		identityv1connect.StaffServiceEndStaffProcedure,
		identityv1connect.StaffServiceRestoreStaffProcedure,
		identityv1connect.StaffServiceResetStaffPasswordProcedure,
		identityv1connect.StaffServiceSetOwnerProcedure,
		referralv1connect.ReferralServiceListHeldRewardsProcedure,
		referralv1connect.ReferralServiceResolveHeldRewardProcedure,
		promotionv1connect.VoucherServiceDeactivateVoucherProcedure,
		promotionv1connect.VoucherServiceUpdateVoucherProcedure,
		promotionv1connect.VoucherServiceDeleteVoucherProcedure,
		promotionv1connect.FlashSaleServiceListCampaignsProcedure,
		promotionv1connect.FlashSaleServiceCancelCampaignProcedure,
		promotionv1connect.FlashSaleServiceUpdateCampaignProcedure,
		promotionv1connect.XuServiceGetXuLiabilityProcedure,
		evalv1connect.LabelingServiceNextTaskProcedure,
		evalv1connect.LabelingServiceSubmitLabelProcedure,
		evalv1connect.EvalAdminServiceCreateBatchProcedure,
		evalv1connect.EvalAdminServiceGetBatchReportProcedure,
		evalv1connect.EvalAdminServiceListLabelerStatsProcedure,
		evalv1connect.EvalAdminServiceGetJudgeAgreementProcedure,
		evalv1connect.EvalAdminServiceListReviewItemsProcedure,
		evalv1connect.EvalAdminServiceResolveReviewItemProcedure,
		evalv1connect.FeedbackServiceRecordAssistantFeedbackProcedure,
		shopv1connect.ShopServiceListShopsForStaffProcedure,
		shopv1connect.ShopServiceSetShopSuspensionProcedure,
	}
	var got []string
	for k := range adminProcedures {
		got = append(got, k)
	}
	sort.Strings(got)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("adminProcedures = %v, want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Fatalf("adminProcedures = %v, want %v", got, want)
		}
	}
}

func TestPolicy_GetSearchPerformanceAdminOnly(t *testing.T) {
	proc := analyticsv1connect.AnalyticsQueryServiceGetSearchPerformanceProcedure
	if got := adminProcedures[proc]; got != staffperm.InsightView {
		t.Fatalf("GetSearchPerformance scope = %q, want %q", got, staffperm.InsightView)
	}
	anon := resolvedPrincipal{id: "anonymous", ptype: "anonymous"}
	buyer := resolvedPrincipal{id: "u-1", ptype: "user", scopes: []string{"listing.read"}}
	admin := resolvedPrincipal{id: "u-2", ptype: "user", scopes: []string{"insight.view"}}
	if c := connect.CodeOf(requireProcedureScope(proc, anon)); c != connect.CodeUnauthenticated {
		t.Errorf("anonymous = %v, want unauthenticated", c)
	}
	if c := connect.CodeOf(requireProcedureScope(proc, buyer)); c != connect.CodePermissionDenied {
		t.Errorf("buyer = %v, want permission_denied", c)
	}
	if err := requireProcedureScope(proc, admin); err != nil {
		t.Errorf("admin: %v", err)
	}
}

func TestRequireProcedureScope(t *testing.T) {
	anon := resolvedPrincipal{id: "anonymous", ptype: "anonymous", scopes: []string{"listing.read"}}
	buyer := resolvedPrincipal{id: "u-1", ptype: "user", scopes: []string{"listing.read", "engagement:write"}}
	admin := resolvedPrincipal{id: "u-2", ptype: "user", scopes: []string{"listing.read", "referral.view", "referral.decide", "audit.view", "insight.view", "voucher.edit", "campaign.view", "campaign.edit", "staff.manage", "shop.view", "shop.suspend", "eval.label", "eval.admin", "ai:use", "order.view", "return.view", "return.decide", "order.force_cancel", "cod_flag.view", "cod_flag.decide", "kyc.view", "kyc.open_document", "kyc.decide", "user.view", "user.set_status", "payout.view", "payout.decide", "wallet.view", "wallet.adjust", "refund.view", "refund.decide", "xu.view", "moderation.view", "moderation.decide", "report.view", "report.decide", "review.view", "review.hide", "dispute.view", "dispute.decide", "shipment.view", "shipment.edit"}}
	service := resolvedPrincipal{id: "svc-order", ptype: "service", scopes: []string{"audit.write"}}

	for proc := range adminProcedures {
		for _, c := range []struct {
			name string
			p    resolvedPrincipal
			want connect.Code
		}{
			{"anonymous", anon, connect.CodeUnauthenticated},
			{"buyer", buyer, connect.CodePermissionDenied},
			{"service without admin", service, connect.CodePermissionDenied},
			{"admin", admin, 0},
		} {
			err := requireProcedureScope(proc, c.p)
			if c.want == 0 {
				if err != nil {
					t.Errorf("%s as %s: unexpected %v", proc, c.name, err)
				}
			} else if connect.CodeOf(err) != c.want {
				t.Errorf("%s as %s: got %v, want %v", proc, c.name, err, c.want)
			}
		}
	}
	// Ungated procedures never fail the policy.
	if err := requireProcedureScope(listingv1connect.ListingServiceGetListingProcedure, anon); err != nil {
		t.Errorf("ungated procedure rejected: %v", err)
	}
}

// Scenarios: User enforcement edge: Anonymous caller is rejected at the edge /
// Seller without admin scope is denied (policy level, both AccountAdmin procedures).
func TestAccountAdminProceduresPolicyGate(t *testing.T) {
	anon := resolvedPrincipal{id: "anonymous", ptype: "anonymous"}
	seller := resolvedPrincipal{id: "u-3", ptype: "user", scopes: []string{"listing.read", "listing.write"}}
	admin := resolvedPrincipal{id: "u-2", ptype: "user", scopes: []string{"admin", "user.view", "user.set_status"}}
	for _, proc := range []string{
		identityv1connect.AccountAdminServiceListUsersProcedure,
		identityv1connect.AccountAdminServiceSetUserStatusProcedure,
	} {
		if c := connect.CodeOf(requireProcedureScope(proc, anon)); c != connect.CodeUnauthenticated {
			t.Errorf("%s anonymous = %v, want unauthenticated", proc, c)
		}
		if c := connect.CodeOf(requireProcedureScope(proc, seller)); c != connect.CodePermissionDenied {
			t.Errorf("%s seller = %v, want permission_denied", proc, c)
		}
		if err := requireProcedureScope(proc, admin); err != nil {
			t.Errorf("%s admin: %v", proc, err)
		}
	}
}

func TestPromotionAndStaffPolicyEntries(t *testing.T) {
	want := map[string]string{
		promotionv1connect.VoucherServiceDeactivateVoucherProcedure:                   staffperm.VoucherEdit,
		promotionv1connect.VoucherServiceUpdateVoucherProcedure:                       staffperm.VoucherEdit,
		promotionv1connect.VoucherServiceDeleteVoucherProcedure:                       staffperm.VoucherEdit,
		promotionv1connect.FlashSaleServiceListCampaignsProcedure:                     staffperm.CampaignView,
		promotionv1connect.FlashSaleServiceCancelCampaignProcedure:                    staffperm.CampaignEdit,
		promotionv1connect.FlashSaleServiceUpdateCampaignProcedure:                    staffperm.CampaignEdit,
		promotionv1connect.XuServiceGetXuLiabilityProcedure:                           staffperm.XuView,
		paymentv1connect.PaymentServiceListPayoutsProcedure:                           staffperm.PayoutView,
		paymentv1connect.PaymentServiceResolvePayoutProcedure:                         staffperm.PayoutDecide,
		paymentv1connect.PaymentServiceListProviderRefundsProcedure:                   staffperm.RefundView,
		paymentv1connect.PaymentServiceResolveProviderRefundProcedure:                 staffperm.RefundDecide,
		paymentv1connect.PaymentServiceCreateAdjustmentProcedure:                      staffperm.WalletAdjust,
		paymentv1connect.PaymentServiceListAdjustmentsProcedure:                       staffperm.WalletAdjust,
		paymentv1connect.PaymentServiceListReconciliationItemsProcedure:               staffperm.WalletAdjust,
		paymentv1connect.PaymentServiceListSellerDebtsProcedure:                       staffperm.WalletView,
		verificationv1connect.VerificationServiceReviewKycProcedure:                   staffperm.KycDecide,
		verificationv1connect.VerificationServiceListKycSubmissionsProcedure:          staffperm.KycView,
		verificationv1connect.VerificationServiceGetKycDocumentUrlProcedure:           staffperm.KycOpenDocument,
		identityv1connect.AccountAdminServiceListUsersProcedure:                       staffperm.UserView,
		identityv1connect.AccountAdminServiceSetUserStatusProcedure:                   staffperm.UserSetStatus,
		auditv1connect.AuditServiceQueryAuditLogProcedure:                             staffperm.AuditView,
		identityv1connect.AccountAdminServiceCreateLabelerProcedure:                   staffperm.StaffManage,
		identityv1connect.AccountAdminServiceGetAccountStatsProcedure:                 staffperm.InsightView,
		referralv1connect.ReferralServiceListHeldRewardsProcedure:                     staffperm.ReferralView,
		referralv1connect.ReferralServiceResolveHeldRewardProcedure:                   staffperm.ReferralDecide,
		analyticsv1connect.AnalyticsQueryServiceGetTrackingQualityReportProcedure:     staffperm.InsightView,
		analyticsv1connect.AnalyticsQueryServiceGetRecommendationPerformanceProcedure: staffperm.InsightView,
		analyticsv1connect.AnalyticsQueryServiceGetSearchPerformanceProcedure:         staffperm.InsightView,
		analyticsv1connect.AnalyticsQueryServiceGetChannelFunnelProcedure:             staffperm.InsightView,
		analyticsv1connect.AnalyticsQueryServiceGetRetentionCohortsProcedure:          staffperm.InsightView,
		analyticsv1connect.AnalyticsQueryServiceGetExperimentReadoutProcedure:         staffperm.InsightView,
		analyticsv1connect.AnalyticsQueryServiceGetAiSurfaceReportProcedure:           staffperm.InsightView,
		identityv1connect.StaffServiceCreateStaffProcedure:                            staffperm.StaffManage,
		identityv1connect.StaffServiceListStaffProcedure:                              staffperm.StaffManage,
		identityv1connect.StaffServiceSetStaffGroupsProcedure:                         staffperm.StaffManage,
		identityv1connect.StaffServiceCreateStaffGroupProcedure:                       staffperm.StaffManage,
		identityv1connect.StaffServiceListStaffGroupsProcedure:                        staffperm.StaffManage,
		shopv1connect.ShopServiceListShopsForStaffProcedure:                           staffperm.ShopView,
		shopv1connect.ShopServiceSetShopSuspensionProcedure:                           staffperm.ShopSuspend,
		identityv1connect.StaffServiceGetStaffProcedure:                               staffperm.StaffManage,
		identityv1connect.StaffServiceUpdateStaffGroupProcedure:                       staffperm.StaffManage,
		identityv1connect.StaffServiceArchiveStaffGroupProcedure:                      staffperm.StaffManage,
		identityv1connect.StaffServiceEndStaffProcedure:                               staffperm.StaffManage,
		identityv1connect.StaffServiceRestoreStaffProcedure:                           staffperm.StaffManage,
		identityv1connect.StaffServiceResetStaffPasswordProcedure:                     staffperm.StaffManage,
		identityv1connect.StaffServiceSetOwnerProcedure:                               staffperm.StaffManage,
		logisticsv1connect.LogisticsServiceListParcelsProcedure:                       staffperm.ShipmentView,
		logisticsv1connect.LogisticsServiceGetParcelProcedure:                         staffperm.ShipmentView,
		logisticsv1connect.LogisticsServiceGetParcelStatsProcedure:                    staffperm.ShipmentView,
		logisticsv1connect.LogisticsServiceMoveParcelProcedure:                        staffperm.ShipmentEdit,
		logisticsv1connect.LogisticsServiceMoveParcelsProcedure:                       staffperm.ShipmentEdit,
		orderv1connect.OrderServiceListOrdersForStaffProcedure:                        staffperm.OrderView,
		orderv1connect.OrderServiceListReturnsForStaffProcedure:                       staffperm.ReturnView,
		orderv1connect.OrderServiceCloseCashClaimProcedure:                            staffperm.ReturnDecide,
		orderv1connect.OrderServiceCloseDisputeHoldProcedure:                          staffperm.DisputeDecide,
		orderv1connect.OrderServiceGetDeliveryDetailsProcedure:                        staffperm.ShipmentView,
		orderv1connect.OrderServiceForceFailSagaProcedure:                             staffperm.OrderForceCancel,
		orderv1connect.OrderServiceListSellerCodFlagsProcedure:                        staffperm.CodFlagView,
		orderv1connect.OrderServiceResolveSellerCodFlagProcedure:                      staffperm.CodFlagDecide,
		listingv1connect.ListingServiceListModerationQueueProcedure:                   staffperm.ModerationView,
		listingv1connect.ListingServiceModerateListingProcedure:                       staffperm.ModerationDecide,
		engagementv1connect.EngagementServiceListDisputesProcedure:                    staffperm.DisputeView,
		engagementv1connect.EngagementServiceResolveDisputeProcedure:                  staffperm.DisputeDecide,
		engagementv1connect.EngagementServiceListReportsProcedure:                     staffperm.ReportView,
		engagementv1connect.EngagementServiceResolveReportProcedure:                   staffperm.ReportDecide,
		engagementv1connect.EngagementServiceListHiddenReviewsProcedure:               staffperm.ReviewView,
		engagementv1connect.EngagementServiceHideReviewProcedure:                      staffperm.ReviewHide,
		engagementv1connect.EngagementServiceUnhideReviewProcedure:                    staffperm.ReviewHide,
		orderv1connect.OrderServiceRetryUndoBookingProcedure:                          staffperm.RefundDecide,
	}
	for proc, scope := range adminProcedures {
		expected, ok := want[proc]
		if !ok {
			if strings.HasPrefix(proc, "/platform.eval.v1.") {
				continue
			}
			t.Errorf("%s has no expected permission", proc)
			continue
		}
		if scope != expected {
			t.Errorf("%s scope = %q, want %q", proc, scope, expected)
		}
	}
}

var reportProcedures = []string{
	analyticsv1connect.AnalyticsQueryServiceGetRetentionCohortsProcedure,
	analyticsv1connect.AnalyticsQueryServiceGetExperimentReadoutProcedure,
	analyticsv1connect.AnalyticsQueryServiceGetAiSurfaceReportProcedure,
}

// Scenario: Procedures are registered as admin-gated.
func TestPolicy_ReportProceduresAreAdminGated(t *testing.T) {
	for _, proc := range reportProcedures {
		if got := adminProcedures[proc]; got != staffperm.InsightView {
			t.Errorf("%s scope = %q, want %q", proc, got, staffperm.InsightView)
		}
	}
}

// Scenario: Anonymous caller is refused at the edge (401); a buyer or seller is refused (403).
func TestPolicy_ReportProceduresRequireAuthentication(t *testing.T) {
	anon := resolvedPrincipal{id: "anonymous", ptype: "anonymous"}
	buyer := resolvedPrincipal{id: "u-1", ptype: "user", scopes: []string{"listing.read"}}
	seller := resolvedPrincipal{id: "u-3", ptype: "user", scopes: []string{"listing.read", "seller"}}
	admin := resolvedPrincipal{id: "u-2", ptype: "user", scopes: []string{"insight.view"}}
	for _, proc := range reportProcedures {
		if c := connect.CodeOf(requireProcedureScope(proc, anon)); c != connect.CodeUnauthenticated {
			t.Errorf("%s anonymous = %v, want unauthenticated", proc, c)
		}
		if c := connect.CodeOf(requireProcedureScope(proc, buyer)); c != connect.CodePermissionDenied {
			t.Errorf("%s buyer = %v, want permission_denied", proc, c)
		}
		if c := connect.CodeOf(requireProcedureScope(proc, seller)); c != connect.CodePermissionDenied {
			t.Errorf("%s seller = %v, want permission_denied", proc, c)
		}
		if err := requireProcedureScope(proc, admin); err != nil {
			t.Errorf("%s admin: %v", proc, err)
		}
	}
}
