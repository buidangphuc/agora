import { type EnumType, proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import { ReviewSentiment } from "../generated/platform/ai/v1/ai_pb";
import {
  TrackingHealth,
  TrackingIssue,
} from "../generated/platform/analytics/v1/analytics_pb";
import {
  DisputeRuling,
  DisputeStatus,
  ReportStatus,
} from "../generated/platform/engagement/v1/engagement_pb";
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
import { AlertType } from "../generated/platform/notification/v1/notification_pb";
import {
  AdCampaignStatus,
  CampaignStatus,
  DiscountType,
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
import { ShopStatus, ShopTheme } from "../generated/platform/shop/v1/shop_pb";
import {
  KycDocumentType,
  KycRejectReason,
  VerificationStatus,
} from "../generated/platform/verification/v1/verification_pb";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";
import { en } from "./labels/en";
import type { LabelSet } from "./labels/types";
import type { ServiceHealthStatus } from "./labels/types";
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

type UnionSet = "voucherState" | "serviceHealth";

const ENUMS: Record<Exclude<LabelSet, UnionSet>, EnumType> = {
  kycDocumentType: proto3.getEnumType(KycDocumentType),
  kycRejectReason: proto3.getEnumType(KycRejectReason),
  moderationReason: proto3.getEnumType(ModerationReason),
  screenFlagSource: proto3.getEnumType(ScreenFlagSource),
  disputeStatus: proto3.getEnumType(DisputeStatus),
  disputeRuling: proto3.getEnumType(DisputeRuling),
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
};

const TABLES: Record<Language, typeof vi> = { vi, en };

const WORDS_THAT_ARE_CODES = ["AI"];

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

  it("read a code in any case", () => {
    expect(labelOf("voucherState", "exhausted")).toBe("Hết lượt");
    expect(labelOf("disputeStatus", "open")).toBe("Đang chờ xử lý");
  });

  it.each(["toString", "constructor", "__proto__"])(
    "read %s as unknown",
    (code) => {
      expect(labelOf("disputeStatus", code)).toBe(vi.unknown);
    },
  );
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
        if (set !== "kycRejectAdvice")
          expect(new Set(texts).size).toBe(named.length);
      });

      it("shows a value that this build does not know as unknown", () => {
        const byNumber = ENUMS[set as keyof typeof ENUMS]?.findNumber(99);
        const unknown = labelOf(set, byNumber?.localName, language);
        expect(unknown).toBe(labelOf(set, undefined, language));
        expect(unknown).toBe(labelOf(set, "99", language));
        expect(unknown).not.toBe("");
        if (set !== "kycRejectAdvice") expect(texts).not.toContain(unknown);
      });
    });

    it("has no Vietnamese letter in English", () => {
      for (const text of Object.values(en[set]))
        expect(text).not.toMatch(VIETNAMESE_LETTER);
    });
  },
);
