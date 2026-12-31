import { describe, expect, it } from "vitest";

import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { orderMoves, takesGoodwillRefund } from "./orderRules";

const now = Date.parse("2027-01-30T00:00:00.000Z");
const ago = (days: number) =>
  new Date(now - days * 24 * 60 * 60 * 1000).toISOString();

const shipped = (shippedAt: string, deliveredAt = "") => ({
  status: OrderStatus.SHIPPED,
  paymentMethod: PaymentMethod.COD,
  shippedAt,
  deliveredAt,
});

describe("the rules of the order page", () => {
  it("a shipped order can be force cancelled only when it hangs", () => {
    expect(orderMoves(shipped(ago(15)), now).cancel).toBe(true);
    expect(orderMoves(shipped(ago(13)), now).cancel).toBe(false);
    expect(orderMoves(shipped(ago(15), ago(1)), now).cancel).toBe(false);
    expect(orderMoves(shipped(""), now).cancel).toBe(false);
  });

  it("a cash order takes a goodwill refund once it is delivered", () => {
    for (const status of [OrderStatus.SHIPPED, OrderStatus.COMPLETED]) {
      const order = { status, paidAt: "" };
      expect(takesGoodwillRefund({ ...order, deliveredAt: ago(1) })).toBe(true);
      expect(takesGoodwillRefund({ ...order, deliveredAt: "" })).toBe(false);
    }
  });
});
