import { describe, expect, it } from "vitest";

import { bookingIdError, transferCodeError } from "./moneyIds";

const WRONG = "Dữ liệu không hợp lệ; ví không thay đổi.";
const FORM = "Mã chuyển khoản gồm AGR và 12 chữ cái hoặc chữ số.";

describe("bookingIdError", () => {
  it.each(["a", "a".repeat(200), " sale:o-1 ", "A0._:/-", "payout:1:back"])(
    "accepts %j",
    (value) => {
      expect(bookingIdError(value)).toBeNull();
    },
  );

  it.each(["", "   ", "a".repeat(201), "a b", "bút", "a\nb", "a;b"])(
    "refuses %j",
    (value) => {
      expect(bookingIdError(value)).toBe(WRONG);
    },
  );
});

describe("transferCodeError", () => {
  it.each(["AGR0TEST0TEST01", " agr0test0test01 "])("accepts %j", (value) => {
    expect(transferCodeError(value)).toBeNull();
  });

  it("asks for a code", () => {
    expect(transferCodeError("  ")).toBe("Vui lòng nhập mã chuyển khoản.");
  });

  it.each([
    "AGR0TEST0TEST0",
    "AGR0TEST0TEST012",
    "ABC0TEST0TEST01",
    "AGR0TEST TEST01",
    "AGR0TEST0TESTé1",
    "AGR0TEST\n0TEST0",
  ])("names the form of %j", (value) => {
    expect(transferCodeError(value)).toBe(FORM);
  });
});
