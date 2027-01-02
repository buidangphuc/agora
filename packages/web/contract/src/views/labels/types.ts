import type { ReviewSentiment } from "../../generated/platform/ai/v1/ai_pb";
import type {
  TrackingHealth,
  TrackingIssue,
} from "../../generated/platform/analytics/v1/analytics_pb";
import type { QuickReply } from "../../generated/platform/chat/v1/chat_pb";
import type { HideReviewReason } from "../../generated/platform/engagement/v1/engagement_pb";
import type { UnhideReviewReason } from "../../generated/platform/engagement/v1/engagement_pb";
import type { DisputeReason } from "../../generated/platform/engagement/v1/engagement_pb";
import type {
  DisputeRuling,
  DisputeStatus,
  ReportStatus,
} from "../../generated/platform/engagement/v1/engagement_pb";
import type { ReviewRejectReason } from "../../generated/platform/eval/v1/eval_pb";
import type {
  ConsentPurpose,
  UserStatus,
  UserStatusReason,
} from "../../generated/platform/identity/v1/identity_pb";
import type {
  ListingStatus,
  ModerationReason,
  ScreenFlagSource,
} from "../../generated/platform/listing/v1/listing_pb";
import type {
  AlertType,
  NotificationCode,
} from "../../generated/platform/notification/v1/notification_pb";
import type { GoodwillReason } from "../../generated/platform/order/v1/order_pb";
import type { CaseCloseReason } from "../../generated/platform/order/v1/order_pb";
import type { SagaStepDetail } from "../../generated/platform/order/v1/order_pb";
import type { ShippingZone } from "../../generated/platform/order/v1/order_pb";
import type {
  OrderStatus,
  ReturnKind,
  ReturnReason,
  ReturnRejectReason,
  ReturnStatus,
  SagaStepKind,
  SagaStepStatus,
  SellerCodFlagOutcome,
  SellerCodFlagStatus,
  UndoAction,
  UndoKind,
  UndoQueue,
  UndoStage,
} from "../../generated/platform/order/v1/order_pb";
import type { RefundByHandReason } from "../../generated/platform/payment/v1/payment_pb";
import type {
  AdjustmentReason,
  PaymentMethod,
  PaymentRefundSource,
  PaymentStatus,
  PayoutFailure,
  PayoutRejectReason,
  PayoutStatus,
  ProviderRefundError,
  ProviderRefundStatus,
  ReconciliationRule,
  SellerDebtCause,
  UndoRefusal,
  UnmatchedMoneyReason,
  WalletEntryStatus,
  WalletTransactionType,
} from "../../generated/platform/payment/v1/payment_pb";
import type {
  AdCampaignStatus,
  CampaignStatus,
  DiscountType,
  PlanAnalytics,
  PlanTier,
  VoucherScope,
} from "../../generated/platform/promotion/v1/promotion_pb";
import type { VoucherRefusal } from "../../generated/platform/promotion/v1/voucher_refusal_pb";
import type { XuEntryKind } from "../../generated/platform/promotion/v1/xu_pb";
import type {
  ReferralHoldSignal,
  ReferralRewardReason,
  ReferralRewardStatus,
} from "../../generated/platform/referral/v1/referral_pb";
import type { ShareTargetType } from "../../generated/platform/sharing/v1/sharing_pb";
import type { ShopSuspensionReason } from "../../generated/platform/shop/v1/shop_pb";
import type {
  ShopStatus,
  ShopTheme,
} from "../../generated/platform/shop/v1/shop_pb";
import type {
  KycDocumentType,
  KycRejectReason,
  VerificationStatus,
} from "../../generated/platform/verification/v1/verification_pb";
import type { VoucherState } from "../vouchers";

export type ServiceHealthStatus =
  | "HEALTHY"
  | "DEGRADED"
  | "IDLE"
  | "NO_DATA"
  | "UNKNOWN";

type NoticeCode = keyof typeof NotificationCode;

type DeliveryEnd =
  | "PARCEL_RETURNED"
  | "PARCEL_LOST"
  | "PARCEL_DAMAGED"
  | "PICKUP_FAILED";

export interface Labels {
  kycDocumentType: Record<keyof typeof KycDocumentType, string>;
  kycRejectReason: Record<keyof typeof KycRejectReason, string>;
  moderationReason: Record<keyof typeof ModerationReason, string>;
  screenFlagSource: Record<keyof typeof ScreenFlagSource, string>;
  disputeStatus: Record<keyof typeof DisputeStatus, string>;
  disputeRuling: Record<keyof typeof DisputeRuling, string>;
  disputeRulingBuyer: Record<keyof typeof DisputeRuling, string>;
  voucherRefusal: Record<keyof typeof VoucherRefusal, string>;
  discountType: Record<keyof typeof DiscountType, string>;
  voucherScope: Record<keyof typeof VoucherScope, string>;
  voucherState: Record<Uppercase<VoucherState>, string>;
  listingStatus: Record<keyof typeof ListingStatus, string>;
  verificationStatus: Record<keyof typeof VerificationStatus, string>;
  kycRejectAdvice: Record<keyof typeof KycRejectReason, string>;
  campaignStatus: Record<keyof typeof CampaignStatus, string>;
  planTier: Record<keyof typeof PlanTier, string>;
  adCampaignStatus: Record<keyof typeof AdCampaignStatus, string>;
  shopStatus: Record<keyof typeof ShopStatus, string>;
  shopTheme: Record<keyof typeof ShopTheme, string>;
  userStatus: Record<keyof typeof UserStatus, string>;
  userStatusReason: Record<keyof typeof UserStatusReason, string>;
  trackingHealth: Record<keyof typeof TrackingHealth, string>;
  trackingIssue: Record<keyof typeof TrackingIssue, string>;
  reportStatus: Record<keyof typeof ReportStatus, string>;
  referralRewardStatus: Record<keyof typeof ReferralRewardStatus, string>;
  referralRewardBuyer: Record<keyof typeof ReferralRewardStatus, string>;
  referralHoldSignal: Record<keyof typeof ReferralHoldSignal, string>;
  referralRewardReason: Record<keyof typeof ReferralRewardReason, string>;
  xuEntryKind: Record<keyof typeof XuEntryKind, string>;
  alertType: Record<keyof typeof AlertType, string>;
  shareTargetType: Record<keyof typeof ShareTargetType, string>;
  consentPurpose: Record<keyof typeof ConsentPurpose, string>;
  reviewSentiment: Record<keyof typeof ReviewSentiment, string>;
  serviceHealth: Record<Exclude<ServiceHealthStatus, "UNKNOWN">, string>;
  notificationTitle: Record<NoticeCode, string>;
  notificationBody: Record<NoticeCode, string>;
  chatNotice: Record<"UNNAMED" | "ERASED", string>;
  deliveryEndBuyer: Record<DeliveryEnd, string>;
  deliveryEndSeller: Record<DeliveryEnd, string>;
  undoStage: Record<keyof typeof UndoStage, string>;
  undoStageBuyer: Record<keyof typeof UndoStage, string>;
  undoStageSeller: Record<keyof typeof UndoStage, string>;
  undoStageStaff: Record<keyof typeof UndoStage, string>;
  undoKind: Record<keyof typeof UndoKind, string>;
  returnReason: Record<keyof typeof ReturnReason, string>;
  returnRejectReason: Record<keyof typeof ReturnRejectReason, string>;
  returnKind: Record<keyof typeof ReturnKind, string>;
  returnKindChoice: Record<
    Exclude<keyof typeof ReturnKind, "UNSPECIFIED">,
    string
  >;
  returnKindNote: Record<
    "REFUND_ONLY" | "REFUND_ONLY_BLOCKED" | "GOODS_BLOCKED",
    string
  >;
  returnReasonChoice: Record<
    Exclude<keyof typeof ReturnReason, "UNSPECIFIED">,
    string
  >;
  quoteLine: Record<
    "PARTS" | "SHIPPING" | "NO_SHIPPING" | "CASH" | "LESS" | "NOTHING",
    string
  >;
  returnAmount: Record<
    "MAX" | "EMPTY" | "INVALID" | "ABOVE" | "NOTHING_LEFT",
    string
  >;
  noMoney: Record<
    | "RETURN_REQUESTED_SELLER"
    | "REFUND_SCHEDULED_SELLER"
    | "REFUND_DECIDED_SELLER"
    | "BUYER_REFUND_SCHEDULED"
    | "BUYER_REFUND_BOOKING"
    | "SELLER_REFUND_BOOKING"
    | "STAFF_REFUND_BOOKING"
    | "DISPUTE_OPENED_SELLER"
    | "BUYER_IN_DISPUTE"
    | "SELLER_IN_DISPUTE"
    | "STAFF_IN_DISPUTE",
    string
  >;
  undoRefusal: Record<keyof typeof UndoRefusal, string>;
  undoQueue: Record<keyof typeof UndoQueue, string>;
  undoAction: Record<keyof typeof UndoAction, string>;
  refundDestination: Record<
    "MOCK_MOMO" | "MOCK_BANK" | "MOCK_CARD" | "OTHER",
    string
  >;
  undoFact: Record<
    | "XU_COMING"
    | "XU_RETURNED"
    | "LESS_THAN_ASKED"
    | "LATE_MONEY"
    | "BORNE_BY_AGORA"
    | "WALLET"
    | "WALLET_ADDED"
    | "PARTS_UNKNOWN"
    | "BOOKING_REFUSED"
    | "BOOKING_WAITING"
    | "SHIPPING"
    | "SHIPPING_OF_TOTAL"
    | "NOTHING_DUE"
    | "NOTHING_MORE"
    | "WITHOUT_GOODS_BUYER"
    | "WITHOUT_GOODS_SELLER"
    | "WITHOUT_GOODS_STAFF"
    | "GOODS_BACK_ASKED"
    | "GOODS_BACK_AWAITED"
    | "STOCK_OWED"
    | "STOCK_RETURNED"
    | "STOCK_WRITTEN_OFF"
    | "DISPUTE_CASH_REPORTED"
    | "ORDER_MONEY_HELD"
    | "AWARDED_PART"
    | "AWARDED"
    | "DISPUTE_UNCONFIRMED",
    string
  >;
  phrase: Record<
    | "VOUCHER_MIN_SPEND"
    | "BEFORE"
    | "AT"
    | "AT_NONE"
    | "LATEST"
    | "DISPUTE_BEFORE"
    | "DISPUTE_FROM"
    | "SETTLES_AT"
    | "OBJECT_BEFORE"
    | "EXPECTED"
    | "OF_AMOUNT"
    | "XU_BACK"
    | "SHIP_BY"
    | "RETURN_UNTIL"
    | "REFUND_BACK"
    | "PARTS_BOTH"
    | "CHARGE_MAYBE_PAID"
    | "CHARGE_NOT_TAKEN"
    | "ARRIVAL_BY_HAND"
    | "ARRIVAL_TO"
    | "ORDER_DELIVERED"
    | "PAID_BY_HAND"
    | "ORDER_REFUND"
    | "OF_ORDER"
    | "CORRECTION_NOTE"
    | "UNITS"
    | "OF_UNITS"
    | "GOODS_BACK"
    | "ORDER_MONEY_HELD"
    | "CASH_OWED_BUYER"
    | "CASH_SAID_BUYER"
    | "CASH_DISPUTE_BEFORE"
    | "CASH_CLOSED_BUYER"
    | "CASH_OWED_SELLER"
    | "CASH_SAID_SELLER"
    | "CASH_CLOSED_SELLER",
    string
  >;
  quickReply: Record<keyof typeof QuickReply, string>;
  planAnalytics: Record<keyof typeof PlanAnalytics, string>;
  providerRefundError: Record<keyof typeof ProviderRefundError, string>;
  planBenefit: Record<
    | "LISTINGS"
    | "LISTINGS_UNLIMITED"
    | "FEATURED"
    | "FEATURED_UNLIMITED"
    | "PRIORITY_SUPPORT",
    string
  >;
  orderStatus: Record<keyof typeof OrderStatus, string>;
  returnStatus: Record<keyof typeof ReturnStatus, string>;
  hideReviewReason: Record<keyof typeof HideReviewReason, string>;
  unhideReviewReason: Record<keyof typeof UnhideReviewReason, string>;
  disputeReason: Record<keyof typeof DisputeReason, string>;
  shopSuspensionReason: Record<keyof typeof ShopSuspensionReason, string>;
  goodwillReason: Record<keyof typeof GoodwillReason, string>;
  caseCloseReason: Record<keyof typeof CaseCloseReason, string>;
  refundByHandReason: Record<keyof typeof RefundByHandReason, string>;
  reviewRejectReason: Record<keyof typeof ReviewRejectReason, string>;
  sagaStepDetail: Record<keyof typeof SagaStepDetail, string>;
  shippingZone: Record<keyof typeof ShippingZone, string>;
  listingAttribute: Record<"BRAND" | "ORIGIN" | "WEIGHT", string>;
  sagaStepKind: Record<keyof typeof SagaStepKind, string>;
  sagaStepStatus: Record<keyof typeof SagaStepStatus, string>;
  sellerCodFlagStatus: Record<keyof typeof SellerCodFlagStatus, string>;
  sellerCodFlagOutcome: Record<keyof typeof SellerCodFlagOutcome, string>;
  paymentMethod: Record<keyof typeof PaymentMethod, string>;
  paymentStatus: Record<keyof typeof PaymentStatus, string>;
  paymentRefundSource: Record<keyof typeof PaymentRefundSource, string>;
  payoutStatus: Record<keyof typeof PayoutStatus, string>;
  walletTransactionType: Record<keyof typeof WalletTransactionType, string>;
  walletEntryStatus: Record<keyof typeof WalletEntryStatus, string>;
  providerRefundStatus: Record<keyof typeof ProviderRefundStatus, string>;
  unmatchedMoneyReason: Record<keyof typeof UnmatchedMoneyReason, string>;
  payoutStatusStaff: Record<keyof typeof PayoutStatus, string>;
  payoutFailure: Record<keyof typeof PayoutFailure, string>;
  payoutRejectReason: Record<keyof typeof PayoutRejectReason, string>;
  sellerDebtCause: Record<keyof typeof SellerDebtCause, string>;
  adjustmentReason: Record<keyof typeof AdjustmentReason, string>;
  unmatchedMoneyReasonBuyer: Record<keyof typeof UnmatchedMoneyReason, string>;
  reconciliationRule: Record<keyof typeof ReconciliationRule, string>;
  erasedText: Record<"MESSAGE" | "PERSON" | "ACCOUNT", string>;
  unknown: string;
}

export type LabelSet = Exclude<keyof Labels, "unknown">;
