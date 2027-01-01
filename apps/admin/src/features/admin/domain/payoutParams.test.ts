import { describe, expect, it } from "vitest";

import {
  PAYOUT_FILTERS,
  maskAccountNumber,
  parsePayoutParams,
  payoutView,
  payoutsHref,
} from "./payoutParams";

describe("parsePayoutParams", () => {
  it.each([
    "PENDING",
    "PROCESSING",
    "COMPLETED",
    "FAILED",
    "REJECTED",
    "UNCLAIMED",
  ] as const)("reads the view %s", (status) => {
    expect(
      parsePayoutParams({ status: status.toLowerCase(), cursor: "c1" }),
    ).toEqual({ status, cursor: "c1" });
  });

  it.each([
    [{}, { status: "PENDING", cursor: "" }],
    [{ status: ["rejected", "x"] }, { status: "REJECTED", cursor: "" }],
    [{ status: "unknown" }, { status: "PENDING", cursor: "" }],
    [{ cursor: "x".repeat(513) }, { status: "PENDING", cursor: "" }],
  ])("reads %j", (sp, want) => {
    expect(parsePayoutParams(sp)).toEqual(want);
  });

  it("asks for unclaimed money with the flag and not with a state", () => {
    expect(payoutView("UNCLAIMED")).toEqual({ unclaimed: true });
    expect(payoutView("FAILED")).toEqual({ status: "FAILED" });
    expect(PAYOUT_FILTERS.map((f) => f.label)).toEqual([
      "Chờ duyệt",
      "Cần chuyển tiền",
      "Đã chuyển tiền",
      "Không thành công",
      "Đã từ chối",
      "Tiền trả về không có chủ",
    ]);
  });
});

describe("payoutsHref", () => {
  it("carries the status and the cursor only", () => {
    expect(payoutsHref("PENDING")).toBe("/admin/payouts?status=pending");
    expect(payoutsHref("REJECTED", "a+b=")).toBe(
      "/admin/payouts?status=rejected&cursor=a%2Bb%3D",
    );
  });
});

describe("maskAccountNumber", () => {
  it.each([
    ["0123456789", "******6789"],
    ["******6789", "******6789"],
    ["1234", "****"],
    ["", ""],
  ])("masks %j", (raw, want) => {
    expect(maskAccountNumber(raw)).toBe(want);
  });
});
