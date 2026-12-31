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
      "Đã hoàn một phần",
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
