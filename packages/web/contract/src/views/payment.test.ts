import { describe, expect, it } from "vitest";

import {
  PaymentMethod,
  PaymentStatus,
} from "../generated/platform/payment/v1/payment_pb";
import { getPaymentMethodText, getPaymentStatusText } from "./payment";

describe("payment label helpers", () => {
  it("Order lifecycle: CANCELLED payment status reads Đã hủy", () => {
    expect(getPaymentStatusText(PaymentStatus.CANCELLED)).toBe("Đã hủy");
  });

  it("maps method + status enums to Vietnamese labels", () => {
    expect(getPaymentMethodText(PaymentMethod.COD)).toContain("COD");
    expect(getPaymentStatusText(PaymentStatus.PAID)).toBe("Đã thanh toán");
    expect(getPaymentStatusText(PaymentStatus.PARTIALLY_REFUNDED)).toBe(
      "Đã hoàn một phần",
    );
  });
});
