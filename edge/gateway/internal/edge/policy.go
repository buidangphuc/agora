package edge

import (
	"errors"
	"slices"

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
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

// adminProcedures is the edge procedure policy: exactly these RPCs need their
// mapped scope before they are forwarded (defence in depth; the owning service
// stays the authoritative check). Adding or removing an entry is a spec change
// (openspec service-authz-hardening, edge-route-policy); a test pins the set.
var adminProcedures = map[string]string{
	verificationv1connect.VerificationServiceReviewKycProcedure:                   staffperm.KycDecide,
	verificationv1connect.VerificationServiceListKycSubmissionsProcedure:          staffperm.KycView,
	verificationv1connect.VerificationServiceGetKycDocumentUrlProcedure:           staffperm.KycOpenDocument,
	engagementv1connect.EngagementServiceResolveDisputeProcedure:                  staffperm.DisputeDecide,
	engagementv1connect.EngagementServiceHideReviewProcedure:                      staffperm.ReviewHide,
	engagementv1connect.EngagementServiceUnhideReviewProcedure:                    staffperm.ReviewHide,
	engagementv1connect.EngagementServiceListHiddenReviewsProcedure:               staffperm.ReviewView,
	engagementv1connect.EngagementServiceListDisputesProcedure:                    staffperm.DisputeView,
	engagementv1connect.EngagementServiceListReportsProcedure:                     staffperm.ReportView,
	engagementv1connect.EngagementServiceResolveReportProcedure:                   staffperm.ReportDecide,
	auditv1connect.AuditServiceQueryAuditLogProcedure:                             staffperm.AuditView,
	listingv1connect.ListingServiceModerateListingProcedure:                       staffperm.ModerationDecide,
	listingv1connect.ListingServiceListModerationQueueProcedure:                   staffperm.ModerationView,
	logisticsv1connect.LogisticsServiceListParcelsProcedure:                       staffperm.ShipmentView,
	logisticsv1connect.LogisticsServiceGetParcelProcedure:                         staffperm.ShipmentView,
	logisticsv1connect.LogisticsServiceGetParcelStatsProcedure:                    staffperm.ShipmentView,
	logisticsv1connect.LogisticsServiceMoveParcelProcedure:                        staffperm.ShipmentEdit,
	logisticsv1connect.LogisticsServiceMoveParcelsProcedure:                       staffperm.ShipmentEdit,
	orderv1connect.OrderServiceForceFailSagaProcedure:                             staffperm.OrderForceCancel,
	orderv1connect.OrderServiceGetDeliveryDetailsProcedure:                        staffperm.ShipmentView,
	orderv1connect.OrderServiceListSellerCodFlagsProcedure:                        staffperm.CodFlagView,
	orderv1connect.OrderServiceResolveSellerCodFlagProcedure:                      staffperm.CodFlagDecide,
	orderv1connect.OrderServiceListOrdersForStaffProcedure:                        staffperm.OrderView,
	orderv1connect.OrderServiceListReturnsForStaffProcedure:                       staffperm.ReturnView,
	orderv1connect.OrderServiceCloseCashClaimProcedure:                            staffperm.ReturnDecide,
	orderv1connect.OrderServiceCloseDisputeHoldProcedure:                          staffperm.DisputeDecide,
	orderv1connect.OrderServiceRetryUndoBookingProcedure:                          staffperm.RefundDecide,
	paymentv1connect.PaymentServiceListPayoutsProcedure:                           staffperm.PayoutView,
	paymentv1connect.PaymentServiceListProviderRefundsProcedure:                   staffperm.RefundView,
	paymentv1connect.PaymentServiceResolveProviderRefundProcedure:                 staffperm.RefundDecide,
	paymentv1connect.PaymentServiceResolvePayoutProcedure:                         staffperm.PayoutDecide,
	paymentv1connect.PaymentServiceCreateAdjustmentProcedure:                      staffperm.WalletAdjust,
	paymentv1connect.PaymentServiceListAdjustmentsProcedure:                       staffperm.WalletAdjust,
	paymentv1connect.PaymentServiceListReconciliationItemsProcedure:               staffperm.WalletAdjust,
	paymentv1connect.PaymentServiceListSellerDebtsProcedure:                       staffperm.WalletView,
	identityv1connect.AccountAdminServiceListUsersProcedure:                       staffperm.UserView,
	identityv1connect.AccountAdminServiceSetUserStatusProcedure:                   staffperm.UserSetStatus,
	identityv1connect.AccountAdminServiceCreateLabelerProcedure:                   staffperm.StaffManage,
	identityv1connect.AccountAdminServiceGetAccountStatsProcedure:                 staffperm.InsightView,
	identityv1connect.StaffServiceCreateStaffProcedure:                            staffperm.StaffManage,
	identityv1connect.StaffServiceListStaffProcedure:                              staffperm.StaffManage,
	identityv1connect.StaffServiceSetStaffGroupsProcedure:                         staffperm.StaffManage,
	identityv1connect.StaffServiceCreateStaffGroupProcedure:                       staffperm.StaffManage,
	identityv1connect.StaffServiceListStaffGroupsProcedure:                        staffperm.StaffManage,
	identityv1connect.StaffServiceGetStaffProcedure:                               staffperm.StaffManage,
	identityv1connect.StaffServiceUpdateStaffGroupProcedure:                       staffperm.StaffManage,
	identityv1connect.StaffServiceArchiveStaffGroupProcedure:                      staffperm.StaffManage,
	identityv1connect.StaffServiceEndStaffProcedure:                               staffperm.StaffManage,
	identityv1connect.StaffServiceRestoreStaffProcedure:                           staffperm.StaffManage,
	identityv1connect.StaffServiceResetStaffPasswordProcedure:                     staffperm.StaffManage,
	identityv1connect.StaffServiceSetOwnerProcedure:                               staffperm.StaffManage,
	referralv1connect.ReferralServiceListHeldRewardsProcedure:                     staffperm.ReferralView,
	referralv1connect.ReferralServiceResolveHeldRewardProcedure:                   staffperm.ReferralDecide,
	analyticsv1connect.AnalyticsQueryServiceGetTrackingQualityReportProcedure:     staffperm.InsightView,
	analyticsv1connect.AnalyticsQueryServiceGetRecommendationPerformanceProcedure: staffperm.InsightView,
	analyticsv1connect.AnalyticsQueryServiceGetSearchPerformanceProcedure:         staffperm.InsightView,
	analyticsv1connect.AnalyticsQueryServiceGetChannelFunnelProcedure:             staffperm.InsightView,
	analyticsv1connect.AnalyticsQueryServiceGetRetentionCohortsProcedure:          staffperm.InsightView,
	analyticsv1connect.AnalyticsQueryServiceGetExperimentReadoutProcedure:         staffperm.InsightView,
	analyticsv1connect.AnalyticsQueryServiceGetAiSurfaceReportProcedure:           staffperm.InsightView,
	promotionv1connect.VoucherServiceDeactivateVoucherProcedure:                   staffperm.VoucherEdit,
	promotionv1connect.VoucherServiceUpdateVoucherProcedure:                       staffperm.VoucherEdit,
	promotionv1connect.VoucherServiceDeleteVoucherProcedure:                       staffperm.VoucherEdit,
	promotionv1connect.FlashSaleServiceListCampaignsProcedure:                     staffperm.CampaignView,
	promotionv1connect.FlashSaleServiceCancelCampaignProcedure:                    staffperm.CampaignEdit,
	promotionv1connect.FlashSaleServiceUpdateCampaignProcedure:                    staffperm.CampaignEdit,
	promotionv1connect.XuServiceGetXuLiabilityProcedure:                           staffperm.XuView,
	shopv1connect.ShopServiceListShopsForStaffProcedure:                           staffperm.ShopView,
	shopv1connect.ShopServiceSetShopSuspensionProcedure:                           staffperm.ShopSuspend,
	evalv1connect.LabelingServiceNextTaskProcedure:                                evalLabelScope,
	evalv1connect.LabelingServiceSubmitLabelProcedure:                             evalLabelScope,
	evalv1connect.EvalAdminServiceCreateBatchProcedure:                            evalAdminScope,
	evalv1connect.EvalAdminServiceGetBatchReportProcedure:                         evalAdminScope,
	evalv1connect.EvalAdminServiceListLabelerStatsProcedure:                       evalAdminScope,
	evalv1connect.EvalAdminServiceGetJudgeAgreementProcedure:                      evalAdminScope,
	evalv1connect.EvalAdminServiceListReviewItemsProcedure:                        evalAdminScope,
	evalv1connect.EvalAdminServiceResolveReviewItemProcedure:                      evalAdminScope,
	evalv1connect.FeedbackServiceRecordAssistantFeedbackProcedure:                 aiUseScope,
}

// requireProcedureScope enforces adminProcedures for a resolved principal:
// anonymous -> unauthenticated, verified without the scope -> permission_denied,
// nil otherwise (including for every procedure not in the map).
func requireProcedureScope(procedure string, p resolvedPrincipal) error {
	scope, gated := adminProcedures[procedure]
	if !gated {
		return nil
	}
	if p.unidentified() || p.id == anonymousID {
		return connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	if !slices.Contains(p.scopes, scope) || staffperm.Known(scope) && p.ptype != auth.TypeUser {
		return connect.NewError(connect.CodePermissionDenied, errors.New("insufficient scope"))
	}
	return nil
}
