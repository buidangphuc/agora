import { describe, expect, it } from "vitest";

import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { isOverdue } from "./shipBy";

const NOW = Date.parse("2026-12-24T03:00:00Z");
const HOUR = 3_600_000;

const paid = (shipBy: number) => ({
  status: OrderStatus.PAID,
  paymentMethod: PaymentMethod.MOCK_BANK,
  shipBy: new Date(shipBy).toISOString(),
});

describe("isOverdue (Order lifecycle: overdue shipments are highlighted)", () => {
  it("an order is overdue only strictly after its ship-by time", () => {
    expect(isOverdue(paid(NOW - HOUR), NOW)).toBe(true);
    expect(isOverdue(paid(NOW), NOW)).toBe(false);
    expect(isOverdue(paid(NOW + HOUR), NOW)).toBe(false);
  });
});
