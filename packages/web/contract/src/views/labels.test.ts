import { type EnumType, proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { ReviewSentiment } from "../generated/platform/ai/v1/ai_pb";
import {
  TrackingHealth,
  TrackingIssue,
} from "../generated/platform/analytics/v1/analytics_pb";
import { QuickReply } from "../generated/platform/chat/v1/chat_pb";
import {
  DisputeReason,
  DisputeRuling,
  DisputeStatus,
  HideReviewReason,
  ReportStatus,
  UnhideReviewReason,
} from "../generated/platform/engagement/v1/engagement_pb";
import { ReviewRejectReason } from "../generated/platform/eval/v1/eval_pb";
import {
  ConsentPurpose,
  UserStatus,
  UserStatusReason,
} from "../generated/platform/identity/v1/identity_pb";
import {
  ListingStatus,
  ModerationReason,
  ScreenFlagSource,
} from "../generated/platform/listing/v1/listing_pb";
import {
  AlertType,
  NotificationCode,
  NotificationParams,
} from "../generated/platform/notification/v1/notification_pb";
import {
  CaseCloseReason,
  GoodwillReason,
  OrderStatus,
  ReturnKind,
  ReturnReason,
  ReturnRejectReason,
  ReturnStatus,
  SagaStepDetail,
  SagaStepKind,
  SagaStepStatus,
  SellerCodFlagOutcome,
  SellerCodFlagStatus,
  ShippingZone,
  UndoAction,
  UndoKind,
  UndoQueue,
  UndoStage,
} from "../generated/platform/order/v1/order_pb";
import {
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
  RefundByHandReason,
  SellerDebtCause,
  UndoRefusal,
  UnmatchedMoneyReason,
  WalletEntryStatus,
  WalletTransactionType,
} from "../generated/platform/payment/v1/payment_pb";
import {
  AdCampaignStatus,
  CampaignStatus,
  DiscountType,
  PlanAnalytics,
  PlanTier,
  VoucherScope,
} from "../generated/platform/promotion/v1/promotion_pb";
import { VoucherRefusal } from "../generated/platform/promotion/v1/voucher_refusal_pb";
import { XuEntryKind } from "../generated/platform/promotion/v1/xu_pb";
import {
  ReferralHoldSignal,
  ReferralRewardReason,
  ReferralRewardStatus,
} from "../generated/platform/referral/v1/referral_pb";
import { ShareTargetType } from "../generated/platform/sharing/v1/sharing_pb";
import {
  ShopStatus,
  ShopSuspensionReason,
  ShopTheme,
} from "../generated/platform/shop/v1/shop_pb";
import {
  KycDocumentType,
  KycRejectReason,
  VerificationStatus,
} from "../generated/platform/verification/v1/verification_pb";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";
import { en } from "./labels/en";
import type { LabelSet, Labels, ServiceHealthStatus } from "./labels/types";
import { vi } from "./labels/vi";
import type { VoucherState } from "./vouchers";

const VOUCHER_STATES: Record<Uppercase<VoucherState>, true> = {
  UPCOMING: true,
  ACTIVE: true,
  ENDED: true,
  EXHAUSTED: true,
  STOPPED: true,
};

const SERVICE_STATES: Record<Exclude<ServiceHealthStatus, "UNKNOWN">, true> = {
  HEALTHY: true,
  DEGRADED: true,
  IDLE: true,
  NO_DATA: true,
};

const CHAT_NOTICES: Record<keyof Labels["chatNotice"], true> = {
  UNNAMED: true,
  ERASED: true,
};

const DELIVERY_ENDS: Record<keyof Labels["deliveryEndBuyer"], true> = {
  PARCEL_RETURNED: true,
  PARCEL_LOST: true,
  PARCEL_DAMAGED: true,
  PICKUP_FAILED: true,
};

const REFUND_DESTINATIONS: Record<keyof Labels["refundDestination"], true> = {
  MOCK_MOMO: true,
  MOCK_BANK: true,
  MOCK_CARD: true,
  OTHER: true,
};

const UNDO_FACTS: Record<keyof Labels["undoFact"], true> = {
  XU_COMING: true,
  XU_RETURNED: true,
  LESS_THAN_ASKED: true,
  LATE_MONEY: true,
  BORNE_BY_AGORA: true,
  WALLET: true,
  WALLET_ADDED: true,
  PARTS_UNKNOWN: true,
  BOOKING_REFUSED: true,
  BOOKING_WAITING: true,
  SHIPPING: true,
  SHIPPING_OF_TOTAL: true,
  NOTHING_DUE: true,
  NOTHING_MORE: true,
  WITHOUT_GOODS_BUYER: true,
  WITHOUT_GOODS_SELLER: true,
  WITHOUT_GOODS_STAFF: true,
  GOODS_BACK_ASKED: true,
  GOODS_BACK_AWAITED: true,
  STOCK_OWED: true,
  STOCK_RETURNED: true,
  STOCK_WRITTEN_OFF: true,
  DISPUTE_CASH_REPORTED: true,
  ORDER_MONEY_HELD: true,
  AWARDED_PART: true,
  AWARDED: true,
  DISPUTE_UNCONFIRMED: true,
};

const PHRASES: Record<keyof Labels["phrase"], true> = {
  BEFORE: true,
  AT: true,
  AT_NONE: true,
  LATEST: true,
  DISPUTE_BEFORE: true,
  DISPUTE_FROM: true,
  SETTLES_AT: true,
  OBJECT_BEFORE: true,
  EXPECTED: true,
  OF_AMOUNT: true,
  XU_BACK: true,
  SHIP_BY: true,
  RETURN_UNTIL: true,
  VOUCHER_MIN_SPEND: true,
  REFUND_BACK: true,
  PARTS_BOTH: true,
  CHARGE_MAYBE_PAID: true,
  CHARGE_NOT_TAKEN: true,
  ARRIVAL_BY_HAND: true,
  ARRIVAL_TO: true,
  ORDER_DELIVERED: true,
  PAID_BY_HAND: true,
  ORDER_REFUND: true,
  OF_ORDER: true,
  CORRECTION_NOTE: true,
  UNITS: true,
  OF_UNITS: true,
  GOODS_BACK: true,
  ORDER_MONEY_HELD: true,
  CASH_OWED_BUYER: true,
  CASH_SAID_BUYER: true,
  CASH_DISPUTE_BEFORE: true,
  CASH_CLOSED_BUYER: true,
  CASH_OWED_SELLER: true,
  CASH_SAID_SELLER: true,
  CASH_CLOSED_SELLER: true,
};

const RETURN_KIND_CHOICES: Record<keyof Labels["returnKindChoice"], true> = {
  GOODS: true,
  REFUND_ONLY: true,
};

const RETURN_KIND_NOTES: Record<keyof Labels["returnKindNote"], true> = {
  REFUND_ONLY: true,
  REFUND_ONLY_BLOCKED: true,
  GOODS_BLOCKED: true,
};

const RETURN_REASON_CHOICES: Record<keyof Labels["returnReasonChoice"], true> =
  {
    CHANGED_MIND: true,
    DEFECTIVE: true,
    WRONG_ITEM: true,
    NOT_RECEIVED: true,
    DAMAGED: true,
    OTHER: true,
  };

const QUOTE_LINES: Record<keyof Labels["quoteLine"], true> = {
  PARTS: true,
  SHIPPING: true,
  NO_SHIPPING: true,
  CASH: true,
  LESS: true,
  NOTHING: true,
};

const RETURN_AMOUNTS: Record<keyof Labels["returnAmount"], true> = {
  MAX: true,
  EMPTY: true,
  INVALID: true,
  ABOVE: true,
  NOTHING_LEFT: true,
};

const NO_MONEY: Record<keyof Labels["noMoney"], true> = {
  RETURN_REQUESTED_SELLER: true,
  REFUND_SCHEDULED_SELLER: true,
  REFUND_DECIDED_SELLER: true,
  BUYER_REFUND_SCHEDULED: true,
  BUYER_REFUND_BOOKING: true,
  SELLER_REFUND_BOOKING: true,
  STAFF_REFUND_BOOKING: true,
  DISPUTE_OPENED_SELLER: true,
  BUYER_IN_DISPUTE: true,
  SELLER_IN_DISPUTE: true,
  STAFF_IN_DISPUTE: true,
};

const PLAN_BENEFITS: Record<keyof Labels["planBenefit"], true> = {
  LISTINGS: true,
  LISTINGS_UNLIMITED: true,
  FEATURED: true,
  FEATURED_UNLIMITED: true,
  PRIORITY_SUPPORT: true,
};

const ERASED_TEXTS: Record<keyof Labels["erasedText"], true> = {
  MESSAGE: true,
  PERSON: true,
  ACCOUNT: true,
};

type UnionSet =
  | "voucherState"
  | "serviceHealth"
  | "chatNotice"
  | "deliveryEndBuyer"
  | "deliveryEndSeller"
  | "refundDestination"
  | "undoFact"
  | "phrase"
  | "planBenefit"
  | "erasedText"
  | "returnKindChoice"
  | "returnKindNote"
  | "returnReasonChoice"
  | "quoteLine"
  | "returnAmount"
  | "noMoney"
  | "listingAttribute";

const LISTING_ATTRIBUTES = { BRAND: 0, ORIGIN: 0, WEIGHT: 0 };

const ENUMS: Record<Exclude<LabelSet, UnionSet>, EnumType> = {
  kycDocumentType: proto3.getEnumType(KycDocumentType),
  kycRejectReason: proto3.getEnumType(KycRejectReason),
  moderationReason: proto3.getEnumType(ModerationReason),
  screenFlagSource: proto3.getEnumType(ScreenFlagSource),
  disputeStatus: proto3.getEnumType(DisputeStatus),
  disputeRuling: proto3.getEnumType(DisputeRuling),
  disputeRulingBuyer: proto3.getEnumType(DisputeRuling),
  voucherRefusal: proto3.getEnumType(VoucherRefusal),
  discountType: proto3.getEnumType(DiscountType),
  voucherScope: proto3.getEnumType(VoucherScope),
  listingStatus: proto3.getEnumType(ListingStatus),
  verificationStatus: proto3.getEnumType(VerificationStatus),
  kycRejectAdvice: proto3.getEnumType(KycRejectReason),
  campaignStatus: proto3.getEnumType(CampaignStatus),
  planTier: proto3.getEnumType(PlanTier),
  adCampaignStatus: proto3.getEnumType(AdCampaignStatus),
  shopStatus: proto3.getEnumType(ShopStatus),
  shopTheme: proto3.getEnumType(ShopTheme),
  userStatus: proto3.getEnumType(UserStatus),
  userStatusReason: proto3.getEnumType(UserStatusReason),
  trackingHealth: proto3.getEnumType(TrackingHealth),
  trackingIssue: proto3.getEnumType(TrackingIssue),
  reportStatus: proto3.getEnumType(ReportStatus),
  referralRewardStatus: proto3.getEnumType(ReferralRewardStatus),
  referralRewardBuyer: proto3.getEnumType(ReferralRewardStatus),
  referralHoldSignal: proto3.getEnumType(ReferralHoldSignal),
  referralRewardReason: proto3.getEnumType(ReferralRewardReason),
  xuEntryKind: proto3.getEnumType(XuEntryKind),
  alertType: proto3.getEnumType(AlertType),
  shareTargetType: proto3.getEnumType(ShareTargetType),
  consentPurpose: proto3.getEnumType(ConsentPurpose),
  reviewSentiment: proto3.getEnumType(ReviewSentiment),
  notificationTitle: proto3.getEnumType(NotificationCode),
  notificationBody: proto3.getEnumType(NotificationCode),
  quickReply: proto3.getEnumType(QuickReply),
  providerRefundError: proto3.getEnumType(ProviderRefundError),
  planAnalytics: proto3.getEnumType(PlanAnalytics),
  undoStage: proto3.getEnumType(UndoStage),
  undoStageBuyer: proto3.getEnumType(UndoStage),
  undoStageSeller: proto3.getEnumType(UndoStage),
  undoStageStaff: proto3.getEnumType(UndoStage),
  undoKind: proto3.getEnumType(UndoKind),
  returnReason: proto3.getEnumType(ReturnReason),
  returnKind: proto3.getEnumType(ReturnKind),
  returnRejectReason: proto3.getEnumType(ReturnRejectReason),
  undoRefusal: proto3.getEnumType(UndoRefusal),
  undoQueue: proto3.getEnumType(UndoQueue),
  undoAction: proto3.getEnumType(UndoAction),
  orderStatus: proto3.getEnumType(OrderStatus),
  returnStatus: proto3.getEnumType(ReturnStatus),
  hideReviewReason: proto3.getEnumType(HideReviewReason),
  unhideReviewReason: proto3.getEnumType(UnhideReviewReason),
  disputeReason: proto3.getEnumType(DisputeReason),
  shopSuspensionReason: proto3.getEnumType(ShopSuspensionReason),
  goodwillReason: proto3.getEnumType(GoodwillReason),
  caseCloseReason: proto3.getEnumType(CaseCloseReason),
  refundByHandReason: proto3.getEnumType(RefundByHandReason),
  reviewRejectReason: proto3.getEnumType(ReviewRejectReason),
  sagaStepDetail: proto3.getEnumType(SagaStepDetail),
  shippingZone: proto3.getEnumType(ShippingZone),
  sagaStepKind: proto3.getEnumType(SagaStepKind),
  sagaStepStatus: proto3.getEnumType(SagaStepStatus),
  sellerCodFlagStatus: proto3.getEnumType(SellerCodFlagStatus),
  sellerCodFlagOutcome: proto3.getEnumType(SellerCodFlagOutcome),
  paymentMethod: proto3.getEnumType(PaymentMethod),
  paymentStatus: proto3.getEnumType(PaymentStatus),
  paymentRefundSource: proto3.getEnumType(PaymentRefundSource),
  payoutStatus: proto3.getEnumType(PayoutStatus),
  payoutStatusStaff: proto3.getEnumType(PayoutStatus),
  payoutFailure: proto3.getEnumType(PayoutFailure),
  payoutRejectReason: proto3.getEnumType(PayoutRejectReason),
  sellerDebtCause: proto3.getEnumType(SellerDebtCause),
  adjustmentReason: proto3.getEnumType(AdjustmentReason),
  unmatchedMoneyReasonBuyer: proto3.getEnumType(UnmatchedMoneyReason),
  reconciliationRule: proto3.getEnumType(ReconciliationRule),
  walletTransactionType: proto3.getEnumType(WalletTransactionType),
  walletEntryStatus: proto3.getEnumType(WalletEntryStatus),
  providerRefundStatus: proto3.getEnumType(ProviderRefundStatus),
  unmatchedMoneyReason: proto3.getEnumType(UnmatchedMoneyReason),
};

const SETS: Record<LabelSet, string[]> = {
  ...(Object.fromEntries(
    Object.entries(ENUMS).map(([set, type]) => [
      set,
      type.values.map((v) => v.localName),
    ]),
  ) as Record<Exclude<LabelSet, UnionSet>, string[]>),
  voucherState: Object.keys(VOUCHER_STATES),
  serviceHealth: Object.keys(SERVICE_STATES),
  chatNotice: Object.keys(CHAT_NOTICES),
  deliveryEndBuyer: Object.keys(DELIVERY_ENDS),
  deliveryEndSeller: Object.keys(DELIVERY_ENDS),
  refundDestination: Object.keys(REFUND_DESTINATIONS),
  undoFact: Object.keys(UNDO_FACTS),
  phrase: Object.keys(PHRASES),
  planBenefit: Object.keys(PLAN_BENEFITS),
  erasedText: Object.keys(ERASED_TEXTS),
  returnKindChoice: Object.keys(RETURN_KIND_CHOICES),
  returnKindNote: Object.keys(RETURN_KIND_NOTES),
  returnReasonChoice: Object.keys(RETURN_REASON_CHOICES),
  quoteLine: Object.keys(QUOTE_LINES),
  returnAmount: Object.keys(RETURN_AMOUNTS),
  noMoney: Object.keys(NO_MONEY),
  listingAttribute: Object.keys(LISTING_ATTRIBUTES),
};

const TABLES: Record<Language, typeof vi> = { vi, en };

const WORDS_THAT_ARE_CODES = ["AI", "COD"];

const VIETNAMESE_LETTER = /[\u00c0-\u1ef9]/;

describe("label tables", () => {
  it("hold one table per set and the unknown text", () => {
    const keys = [...Object.keys(SETS), "unknown"].sort();
    expect(Object.keys(vi).sort()).toEqual(keys);
    expect(Object.keys(en).sort()).toEqual(keys);
  });

  it("leave the parcel enums to views/parcels", () => {
    for (const type of Object.values(ENUMS))
      expect(type.typeName).not.toMatch(/^platform\.logistics\./);
  });

  it("read Vietnamese when no language is given", () => {
    expect(DEFAULT_LANGUAGE).toBe("vi");
    expect(labelOf("disputeStatus", "OPEN")).toBe("Đang chờ xử lý");
    expect(labelOf("disputeStatus", "OPEN", "en")).toBe("Open");
    expect(vi.unknown).toBe("Không xác định");
    expect(en.unknown).toBe("Unknown");
  });

  it("say why a transfer failed", () => {
    expect(
      ["NO_ANSWER", "NO_PROVIDER", "REFUSED", "UNSPECIFIED"].map((code) =>
        labelOf("providerRefundError", code),
      ),
    ).toEqual([
      "cổng thanh toán không trả lời",
      "cổng thanh toán không còn được cấu hình",
      "cổng thanh toán từ chối",
      "chưa rõ lý do",
    ]);
  });

  it("read a code in any case", () => {
    expect(labelOf("voucherState", "exhausted")).toBe("Hết lượt");
    expect(labelOf("disputeStatus", "open")).toBe("Đang chờ xử lý");
  });

  it("names no real wallet or card brand", () => {
    const brands =
      /\b(momo|zalo ?pay|vnpay|shopee ?pay|napas|visa|master ?card|jcb|paypal|apple pay|google pay)\b/i;
    for (const table of [vi, en])
      expect(JSON.stringify(table)).not.toMatch(brands);
  });

  it.each(["toString", "constructor", "__proto__"])(
    "read %s as unknown",
    (code) => {
      expect(labelOf("disputeStatus", code)).toBe(vi.unknown);
    },
  );
});

describe("notice texts", () => {
  const PLACEHOLDERS = [
    ...NotificationParams.fields.list().map((f) => f.localName),
    "reason",
    "brand",
    "parts",
    "shipBy",
    "before",
    "returnUntil",
    "refundBack",
    "xuBack",
    "latest",
    "disputeBefore",
    "disputeFrom",
    "objectBefore",
    "ofAmount",
    "destination",
    "undoReason",
    "notCharged",
    "maybeCharged",
    "ofOrder",
    "correctionNote",
    "ofUnits",
    "goodsBack",
    "cashForBuyer",
    "cashForSeller",
  ];
  const placeholders = (text: string) =>
    [...text.matchAll(/\{([^{}]*)\}/g)].map((m) => m[1]).sort();
  const codes = SETS.notificationTitle;
  const sets = ["notificationTitle", "notificationBody"] as const;

  describe.each(sets)("in %s", (set) => {
    it.each(codes)(
      "%s uses fields of the parameters, the same in both languages",
      (code) => {
        const texts = [vi, en].map(
          (table) => (table[set] as Record<string, string>)[code],
        );
        for (const text of texts) {
          for (const name of placeholders(text))
            expect(PLACEHOLDERS).toContain(name);
          expect(text.replace(/\{[^{}]*\}/g, "")).not.toMatch(/[{}]/);
        }
        expect(placeholders(texts[1])).toEqual(placeholders(texts[0]));
      },
    );
  });
});

describe.each(Object.entries(SETS) as [LabelSet, string[]][])(
  "%s",
  (set, names) => {
    const named = names.filter((name) => name !== "UNSPECIFIED");

    describe.each(["vi", "en"] as const)("in %s", (language) => {
      const table = TABLES[language];
      const texts = named.map((name) => labelOf(set, name, language));

      it("has a text for every value of the contract and no other", () => {
        expect(Object.keys(table[set]).sort()).toEqual([...names].sort());
      });

      it("shows words and not the code", () => {
        named.forEach((name, i) => {
          expect(texts[i]).not.toMatch(/^$|[a-z]_[a-z]|[A-Z]_/);
          if (!WORDS_THAT_ARE_CODES.includes(name))
            expect(texts[i]).not.toContain(name);
        });
      });

      it("tells the values apart", () => {
        const same: Partial<Record<LabelSet, string[]>> = {
          notificationBody: ["ORDER_ENDED_BY_DELIVERY_SELLER"],
          notificationTitle: [
            "ORDER_CANCELLED_ALREADY_REFUNDED_BUYER",
            "ORDER_CANCELLED_BEFORE_PAYMENT_BUYER",
            "REFUND_NOTHING_DUE_BUYER",
          ],
        };
        const compared = texts.filter((_, i) => !same[set]?.includes(named[i]));
        if (set !== "kycRejectAdvice")
          expect(new Set(compared).size).toBe(compared.length);
      });

      it("shows a value that this build does not know as unknown", () => {
        const byNumber = ENUMS[set as keyof typeof ENUMS]?.findNumber(99);
        const unknown = labelOf(set, byNumber?.localName, language);
        expect(unknown).toBe(labelOf(set, undefined, language));
        expect(unknown).toBe(labelOf(set, "99", language));
        expect(unknown).not.toBe("");
        if (set !== "kycRejectAdvice" && set !== "returnKind")
          expect(texts).not.toContain(unknown);
      });
    });

    it("has no Vietnamese letter in English", () => {
      for (const text of Object.values(en[set]))
        expect(text).not.toMatch(VIETNAMESE_LETTER);
    });
  },
);
