import { beforeEach, expect, it, vi } from "vitest";

import { OfferUpdateStatus } from "@fe-platform/contract/platform/listing/v1/listing_pb";

import { makeClients } from "./client.js";
import { batchUpdateOffers } from "./listings-offers.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

beforeEach(() => vi.clearAllMocks());

it("sends the changes with the seen values and names every status", async () => {
  const statuses = Object.values(OfferUpdateStatus).filter(
    (s): s is OfferUpdateStatus => typeof s === "number",
  );
  const rpc = vi.fn().mockResolvedValue({
    results: statuses.map((status) => ({
      listingId: "l1",
      variantId: "v1",
      status,
      price: 7n,
      stock: 3,
    })),
  });
  vi.mocked(makeClients).mockReturnValue({
    listing: { batchUpdateOffers: rpc },
  } as never);

  const results = await batchUpdateOffers("key", [
    { listingId: "l1", variantId: "", price: { price: 9, expected: 7 } },
    { listingId: "l1", variantId: "v1", stock: { delta: -2, expected: 5 } },
  ]);

  expect(rpc).toHaveBeenCalledWith({
    idempotencyKey: "key",
    updates: [
      {
        listingId: "l1",
        variantId: "",
        price: { price: 9n, expectedPrice: 7n },
        stock: undefined,
      },
      {
        listingId: "l1",
        variantId: "v1",
        price: undefined,
        stock: { delta: -2, expectedStock: 5 },
      },
    ],
  });
  expect(results.map((r) => r.status)).toEqual([
    "invalid",
    "ok",
    "conflict",
    "stock_below_zero",
    "locked",
    "not_found",
    "invalid",
    "not_applied",
  ]);
  expect(results[1]).toEqual({
    listingId: "l1",
    variantId: "v1",
    status: "ok",
    price: 7,
    stock: 3,
  });
});
