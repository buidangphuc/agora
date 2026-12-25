import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { ListingService } from "@fe-platform/contract/platform/listing/v1/listing_connect";
import { BatchGetStorefrontsResponse } from "@fe-platform/contract/platform/listing/v1/listing_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { batchGetShopNames } from "./shops.js";

it("shop names read a generated BatchGetStorefrontsResponse", async () => {
  const batches: string[][] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(ListingService, {
      batchGetStorefronts: (req) => {
        batches.push(req.sellerIds);
        return new BatchGetStorefrontsResponse({
          shops: [
            { sellerId: "s1", displayName: "Shop Alpha", slug: "alpha" },
            { sellerId: "s2", displayName: "Shop Beta", slug: "beta" },
            { sellerId: "s3", displayName: "", slug: "s3" },
          ],
        });
      },
    });
  });

  const names = await batchGetShopNames(["s1", "s2", "s1", "s3"]);
  expect([...names]).toEqual([
    ["s1", "Shop Alpha"],
    ["s2", "Shop Beta"],
  ]);
  expect(batches).toEqual([["s1", "s2", "s3"]]);
});
