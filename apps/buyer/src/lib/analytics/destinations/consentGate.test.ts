import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

describe("dataLayer consent gating", () => {
  const clearCookie = () => {
    document.cookie = "agora_consent=; Max-Age=0; Path=/";
  };
  const setConsent = (a: 0 | 1) => {
    document.cookie = `agora_consent=v=1&a=${a}&m=0&p=0&ts=1700000000; Path=/`;
  };
  const ecommerceEvents = () =>
    (window.dataLayer ?? []).filter(
      (e) =>
        e &&
        typeof e === "object" &&
        !Array.isArray(e) &&
        typeof (e as Record<string, unknown>).event === "string" &&
        !String((e as Record<string, unknown>).event).startsWith("gtm."),
    );
  const items = [{ itemId: "a", price: 1, index: 1 }];

  beforeEach(() => {
    vi.resetModules();
    clearCookie();
    Reflect.deleteProperty(window, "dataLayer");
    vi.stubEnv("NEXT_PUBLIC_GTM_ID", "GTM-TEST");
  });
  afterEach(() => {
    clearCookie();
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });

  it("[Revoking analytics stops pushes] after a revoke, trackEcommerce pushes no ecommerce event to window.dataLayer", async () => {
    const { applyConsent } = await import("./gtm");
    const { trackEcommerce } = await import(
      "@fe-platform/analytics/dispatcher"
    );
    setConsent(1);
    applyConsent({ analytics: true, marketing: false, personalization: false });
    trackEcommerce("view_item", { items });
    expect(ecommerceEvents()).toHaveLength(1);

    setConsent(0);
    applyConsent({
      analytics: false,
      marketing: false,
      personalization: false,
    });
    trackEcommerce("view_item_list", { currency: "VND", items });
    trackEcommerce("add_to_cart", { items });

    expect(ecommerceEvents()).toHaveLength(1);
    expect(ecommerceEvents()[0].event).toBe("view_item");
  });

  it("[No ecommerce push without analytics consent] no cookie and a=0: list/product views push no ecommerce event, consent default present", async () => {
    const { applyConsent } = await import("./gtm");
    const { trackEcommerce } = await import(
      "@fe-platform/analytics/dispatcher"
    );
    const none = {
      analytics: false,
      marketing: false,
      personalization: false,
    };
    for (const cookie of [null, 0] as const) {
      Reflect.deleteProperty(window, "dataLayer");
      clearCookie();
      if (cookie === 0) setConsent(0);
      applyConsent(none);
      trackEcommerce("view_item_list", { currency: "VND", items });
      trackEcommerce("view_item", { items });

      expect(ecommerceEvents()).toHaveLength(0);
      const hasDefault = ((window.dataLayer ?? []) as unknown[]).some((e) => {
        const a =
          e && typeof e === "object" && "length" in e
            ? Array.from(e as ArrayLike<unknown>)
            : null;
        return a?.[0] === "consent" && a[1] === "default";
      });
      expect(hasDefault).toBe(true);
    }
  });
});
