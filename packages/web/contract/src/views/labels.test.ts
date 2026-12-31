import { type EnumType, proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import {
  DisputeRuling,
  DisputeStatus,
} from "../generated/platform/engagement/v1/engagement_pb";
import {
  ModerationReason,
  ScreenFlagSource,
} from "../generated/platform/listing/v1/listing_pb";
import {
  DiscountType,
  VoucherScope,
} from "../generated/platform/promotion/v1/promotion_pb";
import { VoucherRefusal } from "../generated/platform/promotion/v1/voucher_refusal_pb";
import {
  KycDocumentType,
  KycRejectReason,
} from "../generated/platform/verification/v1/verification_pb";
import { DEFAULT_LANGUAGE, type Language, labelOf } from "./labels";
import { en } from "./labels/en";
import type { LabelSet } from "./labels/types";
import { vi } from "./labels/vi";
import type { VoucherState } from "./vouchers";

const VOUCHER_STATES: Record<Uppercase<VoucherState>, true> = {
  UPCOMING: true,
  ACTIVE: true,
  ENDED: true,
  EXHAUSTED: true,
  STOPPED: true,
};

const ENUMS: Record<Exclude<LabelSet, "voucherState">, EnumType> = {
  kycDocumentType: proto3.getEnumType(KycDocumentType),
  kycRejectReason: proto3.getEnumType(KycRejectReason),
  moderationReason: proto3.getEnumType(ModerationReason),
  screenFlagSource: proto3.getEnumType(ScreenFlagSource),
  disputeStatus: proto3.getEnumType(DisputeStatus),
  disputeRuling: proto3.getEnumType(DisputeRuling),
  voucherRefusal: proto3.getEnumType(VoucherRefusal),
  discountType: proto3.getEnumType(DiscountType),
  voucherScope: proto3.getEnumType(VoucherScope),
};

const SETS: Record<LabelSet, string[]> = {
  ...(Object.fromEntries(
    Object.entries(ENUMS).map(([set, type]) => [
      set,
      type.values.map((v) => v.localName),
    ]),
  ) as Record<Exclude<LabelSet, "voucherState">, string[]>),
  voucherState: Object.keys(VOUCHER_STATES),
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
        expect(new Set(texts).size).toBe(named.length);
      });

      it("shows a value that this build does not know as unknown", () => {
        const byNumber = ENUMS[set as keyof typeof ENUMS]?.findNumber(99);
        const unknown = labelOf(set, byNumber?.localName, language);
        expect(unknown).toBe(labelOf(set, undefined, language));
        expect(unknown).toBe(labelOf(set, "99", language));
        expect(unknown).not.toBe("");
        expect(texts).not.toContain(unknown);
      });
    });

    it("has no Vietnamese letter in English", () => {
      for (const text of Object.values(en[set]))
        expect(text).not.toMatch(VIETNAMESE_LETTER);
    });
  },
);
