import { createRouterTransport } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import {
  BatchGetListingsResponse,
  ListingStatus,
} from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { RecommendationService } from "@fe-platform/contract/platform/recommendation/v1/recommendation_connect";
import {
  RecommendRequest,
  RecommendResponse,
} from "@fe-platform/contract/platform/recommendation/v1/recommendation_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({
  getToken: () => "test-token",
  getPrincipal: () => ({ id: "u1", name: "U", scopes: [] }),
}));

import {
  RecommendationContext,
  getRecommendations,
} from "./recommendations.js";

const requests: RecommendRequest[] = [];

beforeEach(() => {
  requests.length = 0;
  wire.transport = createRouterTransport(({ service }) => {
    service(RecommendationService, {
      recommend: (req) => {
        requests.push(req);
        return new RecommendResponse({
          items: [
            { listingId: "l2", rank: 2, score: 0.5 },
            { listingId: "l1", rank: 1, score: 0.75 },
          ],
          requestId: "req-1",
          placementId: "cart_cross_sell",
          modelVersion: "m1",
        });
      },
    });
    service(ListingService, {
      batchGetListings: (req) =>
        new BatchGetListingsResponse({
          listings: req.ids.map((id) => ({
            id,
            title: `SP ${id}`,
            price: 99000n,
            currency: "VND",
            status: ListingStatus.PUBLISHED,
            sellerId: "s1",
            stock: 3,
          })),
        }),
    });
  });
});

describe("recommendations over the generated contract", () => {
  it("cart cross-sell request and response use the generated types", async () => {
    const result = await getRecommendations({
      context: RecommendationContext.CART,
      contextListingIds: ["c1", "c2"],
      limit: 8,
    });

    expect(requests).toHaveLength(1);
    expect(requests[0].toJson()).toEqual({
      userId: "u1",
      context: "RECOMMENDATION_CONTEXT_CART",
      contextListingIds: ["c1", "c2"],
      limit: 24,
    });
    expect(result).toMatchObject({
      requestId: "req-1",
      placementId: "cart_cross_sell",
      modelVersion: "m1",
    });
    expect(
      result.items.map(({ id, title, price, stock }) => ({
        id,
        title,
        price,
        stock,
      })),
    ).toEqual([
      { id: "l1", title: "SP l1", price: 99000, stock: 3 },
      { id: "l2", title: "SP l2", price: 99000, stock: 3 },
    ]);
  });
});
