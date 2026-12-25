import { createRouterTransport } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { EngagementService } from "@fe-platform/contract/platform/engagement/v1/engagement_connect";
import { ListFollowedSellersResponse } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import { BatchGetStorefrontsResponse } from "@fe-platform/contract/platform/listing/v1/listing_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { listFollowedSellers } from "./engagement.js";

const asked: string[][] = [];

beforeEach(() => {
  asked.length = 0;
  wire.transport = createRouterTransport(({ service }) => {
    service(EngagementService, {
      listFollowedSellers: () =>
        new ListFollowedSellersResponse({ sellerIds: ["s2", "s1", "s3"] }),
    });
    service(ListingService, {
      batchGetStorefronts: (req) => {
        asked.push(req.sellerIds);
        return new BatchGetStorefrontsResponse({
          shops: [
            { sellerId: "s1", displayName: "Shop Alpha", slug: "alpha" },
            { sellerId: "s2", displayName: "Shop Beta", slug: "beta" },
          ],
        });
      },
    });
  });
});

describe("followed sellers over the generated contract", () => {
  it("listFollowedSellers reads generated messages", async () => {
    await expect(listFollowedSellers()).resolves.toEqual([
      { sellerId: "s2", displayName: "Shop Beta" },
      { sellerId: "s1", displayName: "Shop Alpha" },
      { sellerId: "s3", displayName: "" },
    ]);
    expect(asked).toEqual([["s2", "s1", "s3"]]);
  });
});
