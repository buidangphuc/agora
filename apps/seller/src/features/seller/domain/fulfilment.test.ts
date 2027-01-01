import type { ViewOrder } from "@/lib/gateway/orders";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { describe, expect, it } from "vitest";

import { fulfilmentSteps } from "./fulfilment";

const order = (over: Partial<ViewOrder>) =>
  ({
    status: OrderStatus.PENDING,
    paymentMethod: PaymentMethod.MOCK_MOMO,
    paidAt: "",
    ...over,
  }) as ViewOrder;

const marks = (o: ViewOrder) =>
  fulfilmentSteps(o).map((s) => [s.title, s.status]);

const cash = (over: Partial<ViewOrder>) =>
  order({ paymentMethod: PaymentMethod.COD, ...over });

describe("fulfilmentSteps", () => {
  it("names each step with the order status words", () => {
    const steps = fulfilmentSteps(
      order({ status: OrderStatus.PAID, paidAt: "01/10/2026" }),
    );
    expect(steps.map((s) => s.title)).toEqual([
      "Chờ xử lý",
      "Đã thanh toán",
      "Đang giao hàng",
      "Đã giao",
      "Đã hoàn thành",
    ]);
    expect(steps.map((s) => s.id)).toEqual([1, 2, 3, 4, 5]);
  });

  it("a cash order on the road is not paid", () => {
    expect(marks(cash({ status: OrderStatus.SHIPPED }))).toEqual([
      ["Chờ xử lý", "complete"],
      ["Đang giao hàng", "current"],
      ["Đã giao", "upcoming"],
      ["Đã thanh toán", "upcoming"],
      ["Đã hoàn thành", "upcoming"],
    ]);
  });

  it("an order without a payment method reads as cash", () => {
    const titles = fulfilmentSteps(
      order({ paymentMethod: PaymentMethod.UNSPECIFIED }),
    ).map((s) => s.title);
    expect(titles[1]).toBe("Đang giao hàng");
    expect(titles[3]).toBe("Đã thanh toán");
  });

  it("a delivered order is not yet completed", () => {
    const delivered = {
      status: OrderStatus.SHIPPED,
      deliveredAt: "2026-10-03T03:00:00.000Z",
    };
    expect(marks(order({ ...delivered, paidAt: "01/10/2026" }))).toEqual([
      ["Chờ xử lý", "complete"],
      ["Đã thanh toán", "complete"],
      ["Đang giao hàng", "complete"],
      ["Đã giao", "current"],
      ["Đã hoàn thành", "upcoming"],
    ]);
    expect(marks(cash(delivered))).toEqual([
      ["Chờ xử lý", "complete"],
      ["Đang giao hàng", "complete"],
      ["Đã giao", "complete"],
      ["Đã thanh toán", "current"],
      ["Đã hoàn thành", "upcoming"],
    ]);
  });

  it("a completed order has every step complete", () => {
    expect(
      fulfilmentSteps(cash({ status: OrderStatus.COMPLETED })).every(
        (s) => s.status === "complete",
      ),
    ).toBe(true);
  });
});
