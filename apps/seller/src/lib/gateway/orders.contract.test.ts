import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { OrderService } from "@fe-platform/contract/platform/order/v1/order_connect";
import {
  GetOrderResponse,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { getOrder } from "./orders.js";

it("getOrder reads a generated GetOrderResponse", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(OrderService, {
      getOrder: (req) =>
        new GetOrderResponse({
          order: {
            id: req.id,
            buyerId: "b1",
            sellerId: "s1",
            status: OrderStatus.PAID,
            itemsSubtotal: 200000n,
            shippingFee: 20000n,
            discountAmount: 15000n,
            totalAmount: 205000n,
            directRefundedAmount: 50000n,
            currency: "VND",
            paymentMethod: PaymentMethod.COD,
            shippingAddress: {
              recipientName: "Nguyễn Văn A",
              phone: "0900000000",
              street: "1 Lê Lợi",
              province: 79,
              provinceName: "Hồ Chí Minh",
              wardCode: "26740",
              wardName: "Bến Nghé",
            },
            items: [
              {
                id: "i1",
                listingId: "l1",
                variantId: "v1",
                title: "Áo thun",
                variantName: "Đỏ",
                quantity: 2,
                unitPrice: 100000n,
              },
            ],
          },
        }),
    });
  });

  await expect(getOrder("o1")).resolves.toMatchObject({
    id: "o1",
    buyerId: "b1",
    sellerId: "s1",
    status: OrderStatus.PAID,
    statusText: "Đã thanh toán",
    itemsSubtotal: 200000,
    shippingFee: 20000,
    discountAmount: 15000,
    totalAmount: 205000,
    directRefundedAmount: 50000,
    paymentMethodText: "Thanh toán khi nhận hàng (COD)",
    recipientName: "Nguyễn Văn A",
    phone: "0900000000",
    addressFull: "1 Lê Lợi, Bến Nghé, Hồ Chí Minh",
    items: [
      {
        id: "i1",
        listingId: "l1",
        variantId: "v1",
        title: "Áo thun",
        variantName: "Đỏ",
        quantity: 2,
        unitPrice: 100000,
      },
    ],
  });
});
