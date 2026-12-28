import { type EnumType, proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import {
  ModerationReason,
  ScreenFlag,
  ScreenFlagSource,
} from "../generated/platform/listing/v1/listing_pb";
import { VoucherRefusal } from "../generated/platform/promotion/v1/voucher_refusal_pb";
import {
  KycDocumentType,
  KycRejectReason,
} from "../generated/platform/verification/v1/verification_pb";
import {
  KYC_DOCUMENT_TYPES,
  KYC_REJECT_REASONS,
  kycDocumentTypeText,
  kycRejectReasonText,
} from "./kyc";
import {
  DECISION_REASONS,
  REPORT_REASONS,
  moderationReasonText,
  screenFlagText,
} from "./moderation";
import { voucherRefusalText } from "./voucher-refusals";

const sets: Record<
  string,
  { type: EnumType; text: (value: number) => string }
> = {
  "moderation reason": {
    type: proto3.getEnumType(ModerationReason),
    text: moderationReasonText,
  },
  "voucher refusal": {
    type: proto3.getEnumType(VoucherRefusal),
    text: voucherRefusalText,
  },
  "KYC document type": {
    type: proto3.getEnumType(KycDocumentType),
    text: kycDocumentTypeText,
  },
  "KYC reject reason": {
    type: proto3.getEnumType(KycRejectReason),
    text: kycRejectReasonText,
  },
};

describe.each(Object.entries(sets))("%s", (_name, { type, text }) => {
  const named = type.values.filter((v) => v.no !== 0);

  it("has its own Vietnamese text for every value of the contract", () => {
    const texts = named.map((v) => text(v.no));
    expect(new Set(texts).size).toBe(named.length);
    for (const shown of texts)
      expect(shown).not.toMatch(/^$|[a-z]_[a-z]|[A-Z]_/);
  });

  it("shows a value that this build does not know as unknown", () => {
    expect(named.map((v) => text(v.no))).not.toContain(text(99));
    expect(text(99)).toBe(text(0));
  });
});

describe("choices", () => {
  const named = (type: EnumType) =>
    type.values.map((v) => v.no).filter((no) => no !== 0);

  it("lets a moderator give every reason a report can have", () => {
    for (const reason of REPORT_REASONS)
      expect(DECISION_REASONS).toContain(reason);
    expect(REPORT_REASONS).toContain(ModerationReason.SCAM);
  });

  it("keeps only the reason of the server out of the moderation choices", () => {
    const missing = named(proto3.getEnumType(ModerationReason)).filter(
      (no) => !DECISION_REASONS.includes(no),
    );
    expect(missing).toEqual([
      ModerationReason.SELLER_ENFORCEMENT,
      ModerationReason.SHOP_NOT_ACTIVE,
    ]);
  });

  it("offers every KYC document type and reject reason", () => {
    expect([...KYC_DOCUMENT_TYPES].sort()).toEqual(
      named(proto3.getEnumType(KycDocumentType)),
    );
    expect([...KYC_REJECT_REASONS].sort()).toEqual(
      named(proto3.getEnumType(KycRejectReason)),
    );
  });
});

describe("screen flags", () => {
  it.each([
    [
      { source: ScreenFlagSource.KEYWORD, keyword: "replica" },
      "Từ khóa: replica",
    ],
    [
      { source: ScreenFlagSource.AI, reason: ModerationReason.COUNTERFEIT },
      "AI: Hàng giả",
    ],
    [
      { source: ScreenFlagSource.AI_UNREADABLE },
      "AI: không đọc được kết quả kiểm tra",
    ],
    [{}, "Cờ không xác định"],
    [{ source: 99 as ScreenFlagSource }, "Cờ không xác định"],
  ])("shows %o as %s", (flag, text) => {
    expect(screenFlagText(new ScreenFlag(flag))).toBe(text);
  });
});
