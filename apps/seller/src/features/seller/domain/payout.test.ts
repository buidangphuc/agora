import { type EnumType, proto3 } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";

import {
  PayoutFailure,
  PayoutRejectReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { payoutReason } from "./payout";

const sets: [string, EnumType, (value: number) => string | null][] = [
  [
    "FAILED",
    proto3.getEnumType(PayoutFailure),
    (v) => payoutReason("FAILED", v, PayoutRejectReason.UNSPECIFIED),
  ],
  [
    "REJECTED",
    proto3.getEnumType(PayoutRejectReason),
    (v) => payoutReason("REJECTED", PayoutFailure.UNSPECIFIED, v),
  ],
];

describe("payoutReason", () => {
  it.each(sets)("has a reason in words for every code", (_s, type, reason) => {
    const texts = type.values.map((v) => reason(v.no));
    expect(new Set(texts).size).toBe(type.values.length);
    type.values.forEach((v, i) => {
      expect(texts[i]).toBeTruthy();
      expect(texts[i]).not.toContain(v.name);
      expect(texts[i]).not.toContain(v.localName);
      expect(texts[i]).not.toBe("Không xác định");
    });
    expect(reason(99)).toBe(reason(0));
  });

  it.each(["PENDING", "PROCESSING", "COMPLETED", "UNKNOWN"] as const)(
    "gives no reason for a payout that is %s",
    (status) => {
      expect(
        payoutReason(
          status,
          PayoutFailure.NAME_MISMATCH,
          PayoutRejectReason.OTHER,
        ),
      ).toBeNull();
    },
  );
});
