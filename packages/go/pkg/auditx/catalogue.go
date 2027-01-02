package auditx

import "slices"

const (
	ActionAccountDeletionCancel   = "account.deletion_cancel"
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
	ActionListingModerate         = "listing.moderate"
	ActionOrderAdminStatusUpdate  = "order.admin_status_update"
	ActionOrderDeliveryView       = "order.delivery_view"
	ActionOrderForceFail          = "order.force_fail"
	ActionOrderGoodwillRefund     = "order.goodwill_refund"
	ActionOrderStaffView          = "order.staff_view"
	ActionOrderUndoRetry          = "order.undo_retry"
	ActionParcelMove              = "parcel.move"
	ActionPaymentRefundResolve    = "payment.refund_resolve"
	ActionPaymentResolvePayout    = "payment.resolve_payout"
	ActionPaymentWalletAdjust     = "payment.wallet_adjust"
	ActionReferralRewardResolve   = "referral.reward_resolve"
	ActionReportResolve           = "report.resolve"
	ActionReturnAdminStatusUpdate = "return.admin_status_update"
	ActionReturnCashClose         = "return.cash_close"
	ActionReturnCodFlagResolve    = "return.cod_flag_resolve"
	ActionReturnDisputeHoldClose  = "return.dispute_hold_close"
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
	TargetDispute        = "dispute"
	TargetFlashSale      = "flash_sale"
	TargetKycSubmission  = "kyc_submission"
	TargetListing        = "listing"
	TargetOrder          = "order"
	TargetParcel         = "parcel"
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
	ActionListingModerate,
	ActionOrderAdminStatusUpdate,
	ActionOrderDeliveryView,
	ActionOrderForceFail,
	ActionOrderGoodwillRefund,
	ActionOrderStaffView,
	ActionOrderUndoRetry,
	ActionParcelMove,
	ActionPaymentRefundResolve,
	ActionPaymentResolvePayout,
	ActionPaymentWalletAdjust,
	ActionReferralRewardResolve,
	ActionReportResolve,
	ActionReturnAdminStatusUpdate,
	ActionReturnCashClose,
	ActionReturnCodFlagResolve,
	ActionReturnDisputeHoldClose,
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
	TargetDispute,
	TargetFlashSale,
	TargetKycSubmission,
	TargetListing,
	TargetOrder,
	TargetParcel,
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

const MetadataErasureReporterID = "erasure_reporter_id"
