import { createRouterTransport } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { EngagementService } from "@fe-platform/contract/platform/engagement/v1/engagement_connect";
import { ListFollowedSellersResponse } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { ShopService } from "@fe-platform/contract/platform/shop/v1/shop_connect";
import { BatchGetShopsResponse } from "@fe-platform/contract/platform/shop/v1/shop_pb";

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
    service(ShopService, {
      batchGetShops: (req) => {
        asked.push(req.ownerIds);
        return new BatchGetShopsResponse({
          shops: [
            { shopId: "sh1", ownerId: "s1", name: "Shop Alpha" },
            { shopId: "sh2", ownerId: "s2", name: "Shop Beta" },
          ],
        });
      },
    });
  });
});

describe("followed sellers over the generated contract", () => {
  it("listFollowedSellers reads generated messages", async () => {
    await expect(listFollowedSellers()).resolves.toEqual([
      { sellerId: "s2", displayName: "Shop Beta", shopId: "sh2" },
      { sellerId: "s1", displayName: "Shop Alpha", shopId: "sh1" },
      { sellerId: "s3", displayName: "" },
    ]);
    expect(asked).toEqual([["s2", "s1", "s3"]]);
  });
});
