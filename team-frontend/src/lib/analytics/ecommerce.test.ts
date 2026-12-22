import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { trackEcommerce } from "./dispatcher";
import { beaconQueue } from "./queue";

type Wire = Record<string, unknown>;

/** Route the queue through the fetch fallback so the JSON body is inspectable. */
function captureWire() {
  const fetchMock = vi.fn(() => Promise.resolve(new Response(null)));
  vi.stubGlobal("navigator", { sendBeacon: undefined });
  vi.stubGlobal("fetch", fetchMock);
  return () => {
    beaconQueue.flush();
    const calls = fetchMock.mock.calls as unknown as [
      string,
      { body: string },
    ][];
    return calls.flatMap(([, init]) => JSON.parse(init.body) as Wire[]);
  };
}

describe("trackEcommerce beacons", () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    beaconQueue.flush();
  });

  afterEach(() => {
    document.cookie = "agora_consent=; Max-Age=0; Path=/";
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("carries behavioral context only — no authenticated identity (no PII)", () => {
    const wire = captureWire();
    trackEcommerce("view_item", {
      path: "/listing/prod-123",
      items: [{ itemId: "prod-123" }],
    });

    const [beacon] = wire();
    expect(beacon.type).toBe("view");
    expect(beacon.listingId).toBe("prod-123");
    expect(beacon.path).toBe("/listing/prod-123");

    const keys = Object.keys(beacon);
    for (const forbidden of [
      "userId",
      "user",
      "email",
      "name",
      "token",
      "principal",
    ]) {
      expect(keys).not.toContain(forbidden);
    }
  });

  it("generates and persists a stable anonymous id + session id", () => {
    const wire = captureWire();
    trackEcommerce("select_item", { items: [{ itemId: "a" }] });
    trackEcommerce("select_item", { items: [{ itemId: "b" }] });

    const [first, second] = wire();
    expect(first.anonymousId).not.toBe("");
    expect(first.sessionId).not.toBe("");
    expect(second.anonymousId).toBe(first.anonymousId);
    expect(second.sessionId).toBe(first.sessionId);
  });

  it("includes position and query for search impressions", () => {
    const wire = captureWire();
    trackEcommerce("view_item_list", {
      query: "iphone",
      items: [{ itemId: "prod-9", index: 3 }],
    });

    const [beacon] = wire();
    expect(beacon.position).toBe(3);
    expect(beacon.query).toBe("iphone");
  });

  it("defaults missing fields without throwing", () => {
    const wire = captureWire();
    trackEcommerce("add_to_cart");

    const [beacon] = wire();
    expect(beacon.listingId).toBe("");
    expect(beacon.position).toBe(0);
    expect(beacon.query).toBe("");
  });

  it("sends a beacon via navigator.sendBeacon", () => {
    const sendBeacon = vi.fn().mockReturnValue(true);
    vi.stubGlobal("navigator", { sendBeacon });

    trackEcommerce("view_item", {
      path: "/listing/prod-1",
      items: [{ itemId: "prod-1" }],
    });
    beaconQueue.flush();

    expect(sendBeacon).toHaveBeenCalledTimes(1);
    const [url] = sendBeacon.mock.calls[0];
    expect(String(url)).toContain("/api/track");
  });

  it("never throws into the caller when the transport fails", () => {
    const sendBeacon = vi.fn(() => {
      throw new Error("boom");
    });
    const fetchMock = vi.fn(() => {
      throw new Error("network down");
    });
    vi.stubGlobal("navigator", { sendBeacon });
    vi.stubGlobal("fetch", fetchMock);

    expect(() => {
      trackEcommerce("select_item", { items: [{ itemId: "prod-2" }] });
      beaconQueue.flush();
    }).not.toThrow();
  });

  it("[Payload keys limited to schema] purchase is not in dataLayer; beacon carries exactly the schema keys, no buyer PII", () => {
    const wire = captureWire();
    (window as { dataLayer?: unknown[] }).dataLayer = [];
    document.cookie = `agora_consent=v=1&a=1&m=0&p=0&ts=${Math.floor(Date.now() / 1000)}; Path=/`;
    trackEcommerce("purchase", {
      transactionId: "o-1",
      currency: "VND",
      value: 500000,
      path: "/checkout/success",
      items: [{ itemId: "l-1", price: 500000, quantity: 1, index: 2 }],
    });

    const dl = (window as unknown as { dataLayer: Record<string, unknown>[] })
      .dataLayer;
    expect(dl.some((e) => e.event === "purchase")).toBe(false);

    const beacons = wire();
    expect(beacons).toHaveLength(1);
    expect(Object.keys(beacons[0]).sort()).toEqual(
      [
        "anonymousId",
        "currency",
        "eventGroupId",
        "eventId",
        "listingId",
        "path",
        "position",
        "price",
        "quantity",
        "query",
        "referrer",
        "sessionId",
        "transactionId",
        "type",
        "value",
      ].sort(),
    );
  });
  it("[Purchase with missing transaction id is not mapped to GA4] empty transaction_id: no dataLayer purchase, beacon still sent", () => {
    const wire = captureWire();
    (window as { dataLayer?: unknown[] }).dataLayer = [];
    document.cookie = `agora_consent=v=1&a=1&m=0&p=0&ts=${Math.floor(Date.now() / 1000)}; Path=/`;
    trackEcommerce("purchase", {
      transactionId: "",
      path: "/checkout/success",
      items: [{ itemId: "l-1" }],
    });

    const dl = (window as unknown as { dataLayer: Record<string, unknown>[] })
      .dataLayer;
    expect(dl.some((e) => e.event === "purchase")).toBe(false);
    const beacons = wire();
    expect(beacons).toHaveLength(1);
    expect(beacons[0].type).toBe("purchase");
  });
});
