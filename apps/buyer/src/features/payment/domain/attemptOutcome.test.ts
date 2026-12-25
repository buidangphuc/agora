import { describe, expect, it } from "vitest";

import {
  PaymentAttemptStatus as Attempt,
  PaymentStatus as Status,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { attemptOutcome, isPaymentPage } from "./attemptOutcome";

const attempt = (status: Attempt, items: Status[], confirming = false) => ({
  status,
  confirming,
  items: items.map((s) => ({ status: s })),
});

describe("attemptOutcome", () => {
  it.each([
    ["paid", attempt(Attempt.SETTLED, [Status.PAID, Status.PAID])],
    ["paid", attempt(Attempt.FAILED, [Status.PAID])],
    ["paid", attempt(Attempt.SETTLED, [Status.REFUNDED])],
    ["partly", attempt(Attempt.SETTLED, [Status.PAID, Status.CANCELLED])],
    ["unused", attempt(Attempt.SETTLED, [Status.CANCELLED])],
    ["failed", attempt(Attempt.FAILED, [Status.FAILED])],
    ["expired", attempt(Attempt.EXPIRED, [Status.PENDING])],
    ["replaced", attempt(Attempt.SUPERSEDED, [Status.PENDING])],
    ["waiting", attempt(Attempt.STARTED, [Status.PENDING])],
    ["waiting", attempt(Attempt.EXPIRED, [Status.PENDING], true)],
    ["waiting", attempt(Attempt.UNSPECIFIED, [])],
  ])("reads %s from the attempt", (want, given) => {
    expect(attemptOutcome(given)).toBe(want);
  });
});

describe("isPaymentPage", () => {
  it.each(["/checkout/pay/mock/a1", "https://pay.example/x"])(
    "follows %s",
    (url) => expect(isPaymentPage(url)).toBe(true),
  );
  it.each([
    "",
    "//evil.example",
    "/\\evil.example",
    "http://pay.example",
    "javascript:alert(1)",
    "checkout",
  ])("does not follow %s", (url) => expect(isPaymentPage(url)).toBe(false));
});
