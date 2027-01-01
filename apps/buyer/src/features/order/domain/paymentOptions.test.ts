import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { getPaymentMethodText } from "@fe-platform/contract/views/payment";
import { describe, expect, it } from "vitest";

import { offeredOptions } from "./paymentOptions";

describe("payment options", () => {
  it("titles a method with the words of the order page", () => {
    const methods = [
      PaymentMethod.COD,
      PaymentMethod.MOCK_MOMO,
      PaymentMethod.MOCK_BANK,
      PaymentMethod.MOCK_CARD,
    ];
    expect(offeredOptions(methods).map((o) => o.title)).toEqual(
      methods.map((m) => getPaymentMethodText(m)),
    );
  });
});
