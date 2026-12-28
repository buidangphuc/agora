package auditx

import "slices"

const (
	ActionAccountDeletionCancel   = "account.deletion_cancel"
	ActionAdCampaignAdminCreate   = "ad_campaign.admin_create"
	ActionAuthBecomeSeller        = "auth.become_seller"
	ActionAuthHandoffMint         = "auth.handoff_mint"
	ActionAuthHandoffRedeem       = "auth.handoff_redeem"
	ActionCampaignCancel          = "campaign.cancel"
	ActionCampaignUpdate          = "campaign.update"
	ActionDisputeResolve          = "dispute.resolve"
	ActionFlashSaleAdminCreate    = "flash_sale.admin_create"
	ActionKycDocumentView         = "kyc.document_view"
	ActionKycReview               = "kyc.review"
	ActionLabelerCreate           = "labeler.create"
	ActionListingAdminDelete      = "listing.admin_delete"
	ActionListingAdminUpdate      = "listing.admin_update"
	ActionListingModerate         = "listing.moderate"
	ActionOrderAdminStatusUpdate  = "order.admin_status_update"
	ActionOrderForceFail          = "order.force_fail"
	ActionOrderStaffView          = "order.staff_view"
	ActionPaymentAdminRefund      = "payment.admin_refund"
	ActionPaymentRefundResolve    = "payment.refund_resolve"
	ActionPaymentResolvePayout    = "payment.resolve_payout"
	ActionReferralRewardResolve   = "referral.reward_resolve"
	ActionReportResolve           = "report.resolve"
	ActionReturnAdminStatusUpdate = "return.admin_status_update"
	ActionReturnCodFlagResolve    = "return.cod_flag_resolve"
	ActionReturnDisputeRefund     = "return.dispute_refund"
	ActionReviewHide              = "review.hide"
	ActionReviewUnhide            = "review.unhide"
	ActionShipmentAdminCreate     = "shipment.admin_create"
	ActionShopSetSuspension       = "shop.set_suspension"
	ActionStaffCreate             = "staff.create"
	ActionStaffEnd                = "staff.end"
	ActionStaffResetPassword      = "staff.reset_password"
	ActionStaffRestore            = "staff.restore"
	ActionStaffSetGroups          = "staff.set_groups"
	ActionStaffSetOwner           = "staff.set_owner"
	ActionStaffGroupArchive       = "staff_group.archive"
	ActionStaffGroupCreate        = "staff_group.create"
	ActionStaffGroupUpdate        = "staff_group.update"
	ActionUserSetStatus           = "user.set_status"
	ActionVoucherAdminCreate      = "voucher.admin_create"
	ActionVoucherDeactivate       = "voucher.deactivate"
	ActionVoucherDelete           = "voucher.delete"
	ActionVoucherPlatformCreate   = "voucher.platform_create"
	ActionVoucherUpdate           = "voucher.update"
)

const (
	TargetAdCampaign     = "ad_campaign"
	TargetDispute        = "dispute"
	TargetFlashSale      = "flash_sale"
	TargetKycSubmission  = "kyc_submission"
	TargetListing        = "listing"
	TargetOrder          = "order"
	TargetPayment        = "payment"
	TargetPayout         = "payout"
	TargetReferralReward = "referral_reward"
	TargetReport         = "report"
	TargetReturnRequest  = "return_request"
	TargetReview         = "review"
	TargetShop           = "shop"
	TargetStaffGroup     = "staff_group"
	TargetUser           = "user"
	TargetVoucher        = "voucher"
)

var actions = []string{
	ActionAccountDeletionCancel,
	ActionAdCampaignAdminCreate,
	ActionAuthBecomeSeller,
	ActionAuthHandoffMint,
	ActionAuthHandoffRedeem,
	ActionCampaignCancel,
	ActionCampaignUpdate,
	ActionDisputeResolve,
	ActionFlashSaleAdminCreate,
	ActionKycDocumentView,
	ActionKycReview,
	ActionLabelerCreate,
	ActionListingAdminDelete,
	ActionListingAdminUpdate,
	ActionListingModerate,
	ActionOrderAdminStatusUpdate,
	ActionOrderForceFail,
	ActionOrderStaffView,
	ActionPaymentAdminRefund,
	ActionPaymentRefundResolve,
	ActionPaymentResolvePayout,
	ActionReferralRewardResolve,
	ActionReportResolve,
	ActionReturnAdminStatusUpdate,
	ActionReturnCodFlagResolve,
	ActionReturnDisputeRefund,
	ActionReviewHide,
	ActionReviewUnhide,
	ActionShipmentAdminCreate,
	ActionShopSetSuspension,
	ActionStaffCreate,
	ActionStaffEnd,
	ActionStaffResetPassword,
	ActionStaffRestore,
	ActionStaffSetGroups,
	ActionStaffSetOwner,
	ActionStaffGroupArchive,
	ActionStaffGroupCreate,
	ActionStaffGroupUpdate,
	ActionUserSetStatus,
	ActionVoucherAdminCreate,
	ActionVoucherDeactivate,
	ActionVoucherDelete,
	ActionVoucherPlatformCreate,
	ActionVoucherUpdate,
}

var targetTypes = []string{
	TargetAdCampaign,
	TargetDispute,
	TargetFlashSale,
	TargetKycSubmission,
	TargetListing,
	TargetOrder,
	TargetPayment,
	TargetPayout,
	TargetReferralReward,
	TargetReport,
	TargetReturnRequest,
	TargetReview,
	TargetShop,
	TargetStaffGroup,
	TargetUser,
	TargetVoucher,
}

// Actions lists the action names an audit event may carry, in the order of contracts/testdata/audit-catalogue.json.
func Actions() []string { return slices.Clone(actions) }

// TargetTypes lists the target types an audit event may carry, in the order of contracts/testdata/audit-catalogue.json.
func TargetTypes() []string { return slices.Clone(targetTypes) }

// KnownAction reports whether name is an action of the catalogue.
func KnownAction(name string) bool { return slices.Contains(actions, name) }

// KnownTargetType reports whether name is a target type of the catalogue.
func KnownTargetType(name string) bool { return slices.Contains(targetTypes, name) }
