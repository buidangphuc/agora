import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { ShopService } from "@fe-platform/contract/platform/shop/v1/shop_connect";
import { BatchGetShopsResponse } from "@fe-platform/contract/platform/shop/v1/shop_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { batchGetShops } from "./shops.js";

it("shop names read a generated BatchGetShopsResponse", async () => {
  const batches: string[][] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(ShopService, {
      batchGetShops: (req) => {
        batches.push(req.ownerIds);
        return new BatchGetShopsResponse({
          shops: [{ shopId: "sh1", ownerId: "s1", name: "Shop Alpha" }],
        });
      },
    });
  });

  const shops = await batchGetShops(["s1", "s2", "s1"]);
  expect([...shops]).toEqual([["s1", { shopId: "sh1", name: "Shop Alpha" }]]);
  expect(batches).toEqual([["s1", "s2"]]);
});
