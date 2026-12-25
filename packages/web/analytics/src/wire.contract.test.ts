import { afterEach, beforeEach, expect, it, vi } from "vitest";

import fixture from "../testdata/beacons.json";
import type {
  EcommerceItem,
  EcommerceParams,
  GA4EventName,
  WireTrackBeacon,
} from "./schema";

const NOTE = { note: "blue" };
const EVENT_PROPERTIES: Record<GA4EventName, Record<string, string>> = {
  view_item: NOTE,
  select_item: NOTE,
  view_item_list: NOTE,
  add_to_cart: NOTE,
  remove_from_cart: NOTE,
  view_cart: NOTE,
  begin_checkout: NOTE,
  add_shipping_info: NOTE,
  add_payment_info: NOTE,
  purchase: NOTE,
  apply_promotion: NOTE,
  search_filter: NOTE,
  add_to_wishlist: NOTE,
  share: NOTE,
  sign_up: NOTE,
  login: NOTE,
  follow_seller: NOTE,
  referral_redeem: NOTE,
  daily_check_in: NOTE,
  alert_subscribe: NOTE,
  ai_interaction: { surface: "assistant", action: "accepted" },
  experiment_exposure: { flag: "home-layout", variant: "b" },
};

const WIRE_FIELDS: Record<keyof WireTrackBeacon, true> = {
  eventId: true,
  type: true,
  listingId: true,
  sessionId: true,
  anonymousId: true,
  path: true,
  referrer: true,
  position: true,
  query: true,
  placementId: true,
  impressionId: true,
  modelVersion: true,
  properties: true,
  currency: true,
  value: true,
  price: true,
  quantity: true,
  transactionId: true,
  coupon: true,
  itemCategory: true,
  itemListId: true,
  itemListName: true,
  eventGroupId: true,
  shippingTier: true,
  paymentType: true,
  gaClientId: true,
};

const item: Required<EcommerceItem> = {
  itemId: "listing-1",
  itemName: "Ao thun",
  itemCategory: "fashion",
  price: 90000,
  quantity: 2,
  index: 7,
  itemListId: "home_feed",
  itemListName: "Home feed",
  placementId: "placement-1",
  impressionId: "impression-1",
  modelVersion: "model-1",
  sellerId: "seller-1",
};

const params: EcommerceParams = {
  currency: "VND",
  value: 180000,
  coupon: "SALE10",
  transactionId: "transaction-1",
  shippingTier: "STANDARD",
  paymentType: "COD",
  path: "/listing/1",
  referrer: "https://shop.example.vn/search",
  query: "ao thun",
  eventGroupId: "group-1",
};

let fetchMock: ReturnType<typeof vi.fn>;

beforeEach(() => {
  vi.useFakeTimers();
  vi.resetModules();
  fetchMock = vi.fn().mockResolvedValue({ ok: true, status: 202 });
  vi.stubGlobal("fetch", fetchMock);
  vi.stubGlobal("navigator", { sendBeacon: () => false });
  let minted = 0;
  vi.stubGlobal("crypto", {
    randomUUID: () =>
      `00000000-0000-4000-8000-${String(++minted).padStart(12, "0")}`,
  });
  localStorage.setItem("bds_anonymous_id", "visitor-1");
  sessionStorage.setItem("bds_session_id", "session-1");
  document.cookie = "agora_consent=v=1&a=1&m=0&p=1&ts=1760000000";
  document.cookie = "_ga=GA1.1.123456789.987654321";
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  localStorage.clear();
  sessionStorage.clear();
  document.cookie = "agora_consent=; Max-Age=0";
  document.cookie = "_ga=; Max-Age=0";
});

it("every event of the browser has the wire shape that the gateway test posts", async () => {
  const { trackEcommerce } = await import("./dispatcher");
  const names = Object.keys(EVENT_PROPERTIES) as GA4EventName[];
  for (const name of names) {
    const properties = EVENT_PROPERTIES[name];
    trackEcommerce(name, { ...params, properties, items: [item] });
  }
  trackEcommerce("view_cart", {
    ...params,
    properties: NOTE,
    impressionId: "impression-2",
    modelVersion: "model-2",
  });
  await vi.advanceTimersByTimeAsync(2000);

  const sent: WireTrackBeacon[] = fetchMock.mock.calls.flatMap((c) =>
    JSON.parse(c[1].body),
  );
  for (const beacon of sent.slice(0, names.length)) {
    expect(Object.keys(beacon).sort()).toEqual(Object.keys(WIRE_FIELDS).sort());
  }
  expect(sent).toEqual(fixture);
});
