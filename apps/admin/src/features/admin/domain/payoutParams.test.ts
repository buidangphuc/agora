import { describe, expect, it } from "vitest";

import {
  maskAccountNumber,
  parsePayoutParams,
  payoutsHref,
  rejectReasonError,
} from "./payoutParams";

describe("parsePayoutParams", () => {
  it.each([
    [{}, { status: "PENDING", cursor: "" }],
    [
      { status: "completed", cursor: "c1" },
      { status: "COMPLETED", cursor: "c1" },
    ],
    [{ status: ["rejected", "x"] }, { status: "REJECTED", cursor: "" }],
    [{ status: "processing" }, { status: "PENDING", cursor: "" }],
    [{ cursor: "x".repeat(513) }, { status: "PENDING", cursor: "" }],
  ])("reads %j", (sp, want) => {
    expect(parsePayoutParams(sp)).toEqual(want);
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

describe("rejectReasonError", () => {
  it("needs 1 to 200 characters that are not all spaces", () => {
    expect(rejectReasonError("")).toBe("Vui lòng nhập lý do từ chối.");
    expect(rejectReasonError("   ")).toBe("Vui lòng nhập lý do từ chối.");
    expect(rejectReasonError("a".repeat(201))).toBe(
      "Lý do từ chối tối đa 200 ký tự.",
    );
    expect(rejectReasonError("😀".repeat(200))).toBeNull();
    expect(rejectReasonError("Sai số tài khoản")).toBeNull();
  });
});
