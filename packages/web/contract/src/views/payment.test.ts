import { describe, expect, it } from "vitest";

import {
  PaymentMethod,
  PaymentRefundSource,
  PaymentStatus,
  WalletTransactionType,
} from "../generated/platform/payment/v1/payment_pb";
import { labelOf } from "./labels";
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

  it("names an order that needs no payment", () => {
    expect(getPaymentMethodText(PaymentMethod.NOT_NEEDED)).toBe(
      "Không cần thanh toán",
    );
  });

  it.each([
    [PaymentRefundSource.SELLER_OR_ADMIN, "Hoàn tiền thiện chí"],
    [PaymentRefundSource.RETURN, "Yêu cầu của người mua"],
    [PaymentRefundSource.ORDER_CANCEL, "Hủy đơn"],
  ])("names the source %s of a refund", (source, text) => {
    expect(labelOf("paymentRefundSource", PaymentRefundSource[source])).toBe(
      text,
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
