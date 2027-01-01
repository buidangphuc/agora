import { describe, expect, it } from "vitest";

import {
  PaymentMethod,
  PaymentStatus,
  WalletTransactionType,
} from "../generated/platform/payment/v1/payment_pb";
import { ledgerTypeLabel } from "./ledger-labels";
import { getPaymentMethodText, getPaymentStatusText } from "./payment";

describe("payment label helpers", () => {
  it("Order lifecycle: CANCELLED payment status reads Đã hủy", () => {
    expect(getPaymentStatusText(PaymentStatus.CANCELLED)).toBe("Đã hủy");
  });

  it("maps method + status enums to Vietnamese labels", () => {
    expect(getPaymentMethodText(PaymentMethod.COD)).toContain("COD");
    expect(getPaymentStatusText(PaymentStatus.PAID)).toBe("Đã thanh toán");
    expect(getPaymentStatusText(PaymentStatus.PARTIALLY_REFUNDED)).toBe(
      "Đã chấp nhận hoàn một phần",
    );
  });

  it("reads an unknown method and status as unknown", () => {
    for (const value of [0, 99]) {
      expect(getPaymentMethodText(value as PaymentMethod)).toBe(
        "Không xác định",
      );
      expect(getPaymentStatusText(value as PaymentStatus)).toBe(
        "Không xác định",
      );
    }
  });

  it("a booked refund is not called refunded", () => {
    expect(getPaymentStatusText(PaymentStatus.PARTIALLY_REFUNDED)).toBe(
      "Đã chấp nhận hoàn một phần",
    );
    expect(getPaymentStatusText(PaymentStatus.REFUNDED)).toBe(
      "Đã chấp nhận hoàn toàn bộ",
    );
  });
});

describe("ledger labels", () => {
  it("names a compensation of Agora", () => {
    expect(ledgerTypeLabel(12 as WalletTransactionType)).toBe(
      "Agora bù khoản hoàn",
    );
  });
});
