import { describe, expect, it } from "vitest";

import {
  validateDisplayName,
  validateEmail,
  validateIdentifier,
  validatePassword,
  validateRegister,
} from "./credentials";

const base = {
  phone: "0912345678",
  password: "pass1234",
  email: "alice@example.com",
};

describe("validateEmail", () => {
  it.each([
    "a@b.vn",
    " alice.b+tag@Mail.Example.com ",
    `${"a".repeat(64)}@example.com`,
  ])("accepts %j", (email) => {
    expect(validateEmail(email)).toBeUndefined();
  });

  it.each([
    "",
    "alice",
    "alice@example",
    "a@b@example.com",
    "Alice <alice@example.com>",
    "a\nb@example.com",
    "á@example.com",
    `${"a".repeat(65)}@example.com`,
    `a@${"b".repeat(60)}.${"c".repeat(60)}.${"d".repeat(60)}.${"e".repeat(60)}.${"f".repeat(12)}`,
  ])("refuses %j", (email) => {
    expect(validateEmail(email)).toBeTruthy();
  });

  it("a missing address counts as invalid on register", () => {
    const e = validateRegister({
      ...base,
      email: undefined,
      acceptTerms: true,
      acceptPrivacy: true,
    });
    expect(Object.keys(e)).toEqual(["email"]);
  });
});

describe("validateIdentifier", () => {
  it.each([
    "0912345678",
    "+84 912 345 678",
    "84.912.345.678",
    "0084912-345-678",
    "0841234567",
    "an@example.com",
  ])("accepts %j", (raw) => {
    expect(validateIdentifier(raw)).toBeUndefined();
  });

  it.each(["", "alice", "02438123456", "+12025550100", "091234567", "an@"])(
    "refuses %j",
    (raw) => {
      expect(validateIdentifier(raw)).toBeTruthy();
    },
  );
});

describe("validateDisplayName and validatePassword", () => {
  it("counts characters for a name and bytes for a password", () => {
    expect(validateDisplayName("")).toBeUndefined();
    expect(validateDisplayName(` ${"🌸".repeat(40)} `)).toBeUndefined();
    expect(validateDisplayName("a".repeat(41))).toBeTruthy();
    expect(validateDisplayName("An\nBình")).toBeTruthy();
    expect(validateDisplayName("An\u202e")).toBeTruthy();
    expect(validatePassword("a".repeat(72))).toBeUndefined();
    expect(validatePassword("ệ".repeat(25))).toBeTruthy();
    expect(validatePassword("abc")).toBeTruthy();
  });
});

describe("validateRegister acceptance", () => {
  it("[Registering with both boxes checked records two consents] no error when both are accepted", () => {
    expect(
      validateRegister({ ...base, acceptTerms: true, acceptPrivacy: true }),
    ).toEqual({});
  });

  it("[Unchecked box blocks submission] Terms unchecked yields a Vietnamese error on acceptTerms only", () => {
    const e = validateRegister({
      ...base,
      acceptTerms: false,
      acceptPrivacy: true,
    }) as Record<string, string | undefined>;
    expect(e.acceptTerms).toMatch(/đồng ý/i);
    expect(e.acceptPrivacy).toBeUndefined();
  });

  it("[Unchecked box blocks submission] Privacy unchecked yields a Vietnamese error on acceptPrivacy only", () => {
    const e = validateRegister({
      ...base,
      acceptTerms: true,
      acceptPrivacy: false,
    }) as Record<string, string | undefined>;
    expect(e.acceptPrivacy).toMatch(/đồng ý/i);
    expect(e.acceptTerms).toBeUndefined();
  });

  it("[A forged post without acceptance fields is refused] missing acceptance values count as unchecked", () => {
    const e = validateRegister({ ...base } as never) as Record<
      string,
      string | undefined
    >;
    expect(e.acceptTerms).toBeTruthy();
    expect(e.acceptPrivacy).toBeTruthy();
  });
});
