import type { ReviewSentiment } from "../../generated/platform/ai/v1/ai_pb";
import type {
  TrackingHealth,
  TrackingIssue,
} from "../../generated/platform/analytics/v1/analytics_pb";
import type { QuickReply } from "../../generated/platform/chat/v1/chat_pb";
import type {
  DisputeRuling,
  DisputeStatus,
  ReportStatus,
} from "../../generated/platform/engagement/v1/engagement_pb";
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
import type {
  ReturnReason,
  ReturnRejectReason,
  UndoAction,
  UndoKind,
  UndoQueue,
  UndoStage,
} from "../../generated/platform/order/v1/order_pb";
import type {
  ProviderRefundError,
  UndoRefusal,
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

export type MoneyNoticeCode =
  | "ORDER_CANCELLED_PAYMENT_EXPIRED_BUYER"
  | "ORDER_CANCELLED_SELLER_UNAVAILABLE_BUYER"
  | "ORDER_REFUNDED_BUYER"
  | "RETURN_REFUNDED_BUYER"
  | "RETURN_REFUNDED_XU_BUYER"
  | "RETURN_REFUNDED_MONEY_AND_XU_BUYER"
  | "RETURN_SETTLED_OUTSIDE_BUYER";

type NoticeCode = Exclude<keyof typeof NotificationCode, MoneyNoticeCode>;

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
    | "BOOKING_WAITING",
    string
  >;
  phrase: Record<
    | "BEFORE"
    | "AT"
    | "AT_NONE"
    | "LATEST"
    | "DISPUTE_BEFORE"
    | "DISPUTE_FROM"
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
    | "ARRIVAL_TO",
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
  erasedText: Record<"MESSAGE" | "PERSON", string>;
  unknown: string;
}

export type LabelSet = Exclude<keyof Labels, "unknown">;
