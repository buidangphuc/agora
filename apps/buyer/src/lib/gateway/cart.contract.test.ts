import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { CartService } from "@fe-platform/contract/platform/order/v1/order_connect";
import { ReorderResponse } from "@fe-platform/contract/platform/order/v1/order_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { reorder } from "./cart.js";

it("reorder", async () => {
  const orderIds: string[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(CartService, {
      reorder: (req) => {
        orderIds.push(req.orderId);
        return new ReorderResponse({
          cart: {
            userId: "u1",
            items: [
              {
                id: "ci1",
                listingId: "l1",
                variantId: "v1",
                quantity: 2,
                unitPrice: 50000n,
                title: "Áo thun",
                variantName: "Đỏ",
                sellerId: "s1",
              },
            ],
            subtotal: 100000n,
          },
        });
      },
    });
  });

  await expect(reorder("o1")).resolves.toMatchObject({
    userId: "u1",
    subtotal: 100000,
    totalItems: 2,
    items: [
      {
        id: "ci1",
        listingId: "l1",
        variantId: "v1",
        quantity: 2,
        unitPrice: 50000,
        title: "Áo thun",
        variantName: "Đỏ",
        sellerId: "s1",
      },
    ],
  });
  expect(orderIds).toEqual(["o1"]);
});
