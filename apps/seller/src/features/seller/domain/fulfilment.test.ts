import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { describe, expect, it } from "vitest";

import { fulfilmentSteps } from "./fulfilment";

describe("fulfilmentSteps", () => {
  it("names each step with the order status words", () => {
    expect(fulfilmentSteps(OrderStatus.PAID).map((s) => s.title)).toEqual([
      "Chờ xử lý",
      "Đã thanh toán",
      "Đang giao hàng",
      "Đã hoàn thành",
    ]);
  });
});
