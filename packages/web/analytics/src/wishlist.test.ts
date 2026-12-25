import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { trackEcommerce } from "./dispatcher";
import { beaconQueue } from "./queue";

const fetchMock = vi.fn((_url: string, _init: { body: string }) =>
  Promise.resolve(new Response(null)),
);

beforeEach(() => {
  document.cookie = "agora_consent=v=1&a=1&m=0&p=0&ts=1; Path=/";
  window.dataLayer = [];
  vi.stubGlobal("navigator", { sendBeacon: undefined });
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  document.cookie = "agora_consent=; Max-Age=0; Path=/";
  Reflect.deleteProperty(window, "dataLayer");
  vi.unstubAllGlobals();
});

it("favoriting with consent pushes one add_to_wishlist entry and sends one favorite beacon", () => {
  trackEcommerce("add_to_wishlist", { items: [{ itemId: "L1" }] });
  beaconQueue.flush();

  const entries = (window.dataLayer ?? []).filter((e) => "event" in e);
  expect(entries).toEqual([
    { event: "add_to_wishlist", ecommerce: { items: [{ item_id: "L1" }] } },
  ]);
  const beacons = fetchMock.mock.calls.flatMap(([, init]) =>
    JSON.parse(init.body),
  );
  expect(
    beacons.map(({ type, listingId }: Record<string, string>) => ({
      type,
      listingId,
    })),
  ).toEqual([{ type: "favorite", listingId: "L1" }]);
});
