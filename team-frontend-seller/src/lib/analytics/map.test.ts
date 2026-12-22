import { describe, expect, it } from "vitest";
import { ga4ToInternal } from "./map";

// Spec: ga4-purchase-relay / "Browser no longer sends purchase to GA4".
// ga4ToInternal keeps mapping purchase for the first-party beacon.

describe("ga4ToInternal purchase", () => {
  it("[dataLayer has no purchase] first-party beacon type for purchase is still 'purchase'", () => {
    expect(ga4ToInternal("purchase")).toBe("purchase");
  });
});

describe("loop events vocabulary", () => {
  it("maps loop events", () => {
    const cases: Array<[Parameters<typeof ga4ToInternal>[0], string]> = [
      ["sign_up", "sign_up"],
      ["login", "login"],
      ["add_to_wishlist", "favorite"],
      ["follow_seller", "follow_seller"],
      ["referral_redeem", "referral_redeem"],
      ["daily_check_in", "daily_check_in"],
      ["alert_subscribe", "alert_subscribe"],
      ["share", "share"],
    ];
    for (const [ga4, internal] of cases)
      expect(ga4ToInternal(ga4)).toBe(internal);
  });

  it("maps loop events: the unused GA4 name favorite is gone", () => {
    // @ts-expect-error "favorite" is no longer a GA4EventName
    ga4ToInternal("favorite");
  });
});

describe("ai_interaction vocabulary", () => {
  it("maps ai_interaction", () => {
    expect(ga4ToInternal("ai_interaction")).toBe("ai_interaction");
  });
});
