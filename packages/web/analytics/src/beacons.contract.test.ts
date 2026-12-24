import { afterEach, beforeEach, expect, it, vi } from "vitest";

import shared from "../testdata/beacons.json";
import { createAiTracker } from "./ai";
import { trackEcommerce } from "./dispatcher";
import { beaconQueue } from "./queue";
import type { EcommerceParams, GA4EventName } from "./schema";

const item = { itemId: "l1", price: 99000, quantity: 2, itemCategory: "c1" };
const listed = {
  itemId: "l1",
  index: 1,
  itemListId: "home_feed",
  itemListName: "Home feed",
  placementId: "home_feed",
  impressionId: "req-1",
  modelVersion: "m1",
};
const money = { currency: "VND", value: 198000 };
const at = (path: string) => ({ path, referrer: "https://shop.test/" });

const EVENTS: Record<
  Exclude<GA4EventName, "ai_interaction">,
  EcommerceParams
> = {
  view_item: { ...at("/listing/l1"), items: [{ itemId: "l1" }] },
  select_item: { ...at("/"), items: [listed] },
  view_item_list: {
    ...at("/search"),
    query: "áo thun",
    items: [listed, { ...listed, itemId: "l2", index: 2 }],
  },
  add_to_cart: { ...at("/listing/l1"), ...money, items: [item] },
  remove_from_cart: { ...at("/cart"), ...money, items: [item] },
  view_cart: { ...at("/cart"), ...money, items: [item] },
  begin_checkout: { ...at("/checkout"), ...money, items: [item] },
  add_shipping_info: {
    ...at("/checkout"),
    ...money,
    shippingTier: "standard",
    items: [item],
  },
  add_payment_info: {
    ...at("/checkout"),
    ...money,
    paymentType: "COD",
    items: [item],
  },
  purchase: {
    ...at("/checkout/success"),
    ...money,
    transactionId: "o1",
    coupon: "SAVE10",
    items: [item],
  },
  apply_promotion: {
    ...at("/checkout"),
    coupon: "SAVE10",
    properties: { valid: "true" },
  },
  search_filter: { ...at("/search"), query: "áo thun" },
  add_to_wishlist: { ...at("/listing/l1"), items: [{ itemId: "l1" }] },
  share: {
    ...at("/listing/l1"),
    items: [{ itemId: "l1" }],
    properties: { method: "copy", content_type: "listing" },
  },
  sign_up: { ...at("/register"), properties: { method: "password" } },
  login: { ...at("/login"), properties: { method: "password" } },
  follow_seller: { ...at("/shop/s1"), properties: { seller_id: "s1" } },
  referral_redeem: at("/account/referral"),
  daily_check_in: { ...at("/"), properties: { streak: "3" } },
  alert_subscribe: {
    ...at("/listing/l1"),
    items: [{ itemId: "l1" }],
    properties: { alert_type: "price_drop" },
  },
  experiment_exposure: {
    ...at("/"),
    properties: { flag: "home_feed_ranker", variant: "control" },
  },
};

const trackAi = createAiTracker<{ requestId?: string; modelVersion?: string }>({
  attachTo: "event",
  impressionId: (p) => p.requestId,
});

const fetchMock = vi.fn((_url: string, _init: { body: string }) =>
  Promise.resolve(new Response(null)),
);

beforeEach(() => {
  let n = 0;
  localStorage.clear();
  sessionStorage.clear();
  document.cookie = "agora_consent=v=1&a=1&m=0&p=0&ts=1; Path=/";
  document.cookie = "_ga=GA1.1.1234567890.1700000000; Path=/";
  vi.stubGlobal("navigator", { sendBeacon: undefined });
  vi.stubGlobal("fetch", fetchMock);
  vi.stubGlobal("crypto", {
    randomUUID: () =>
      `00000000-0000-4000-8000-${String(++n).padStart(12, "0")}`,
  });
});

afterEach(() => {
  document.cookie = "agora_consent=; Max-Age=0; Path=/";
  document.cookie = "_ga=; Max-Age=0; Path=/";
  vi.unstubAllGlobals();
});

it("builds the shared beacons", () => {
  for (const [name, params] of Object.entries(EVENTS)) {
    trackEcommerce(name as GA4EventName, params);
  }
  trackAi("assistant", "accepted", "l1", {
    requestId: "req-2",
    modelVersion: "mock:v1",
  });
  beaconQueue.flush();

  const sent = fetchMock.mock.calls.flatMap(([, init]) =>
    JSON.parse(init.body),
  );
  expect(sent).toEqual(shared);
});
