import type { PaymentType } from "@fe-platform/analytics";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { getPaymentMethodText } from "@fe-platform/contract/views/payment";

export const PAYMENT_TYPES: Record<PaymentMethod, PaymentType | undefined> = {
  [PaymentMethod.UNSPECIFIED]: undefined,
  [PaymentMethod.COD]: "COD",
  [PaymentMethod.MOCK_MOMO]: "MOCK_MOMO",
  [PaymentMethod.MOCK_BANK]: "MOCK_BANK",
  [PaymentMethod.MOCK_CARD]: "MOCK_CARD",
  [PaymentMethod.NOT_NEEDED]: undefined,
};

export interface PaymentOption {
  method: PaymentMethod;
  title: string;
  desc: string;
  /** Short text for the token icon slot (replaces the old emoji). */
  slot: string;
}

export const PAYMENT_OPTIONS: readonly PaymentOption[] = [
  {
    method: PaymentMethod.COD,
    title: getPaymentMethodText(PaymentMethod.COD),
    desc: "Thanh toán bằng tiền mặt khi shipper giao hàng tận nơi.",
    slot: "COD",
  },
  {
    method: PaymentMethod.MOCK_MOMO,
    title: getPaymentMethodText(PaymentMethod.MOCK_MOMO),
    desc: "Mô phỏng quét mã QR của ví để thanh toán tự động.",
    slot: "Ví",
  },
  {
    method: PaymentMethod.MOCK_BANK,
    title: getPaymentMethodText(PaymentMethod.MOCK_BANK),
    desc: "Mô phỏng chuyển khoản nhanh 24/7.",
    slot: "Bank",
  },
  {
    method: PaymentMethod.MOCK_CARD,
    title: getPaymentMethodText(PaymentMethod.MOCK_CARD),
    desc: "Mô phỏng thanh toán thẻ quốc tế an toàn.",
    slot: "Thẻ",
  },
];

/** The options to show: COD always, the others when the server lists them. */
export function offeredOptions(
  enabled: readonly PaymentMethod[] | null,
): PaymentOption[] {
  return PAYMENT_OPTIONS.filter(
    (o) => o.method === PaymentMethod.COD || enabled?.includes(o.method),
  );
}

export function offeredMethods(
  enabled: readonly PaymentMethod[] | null,
): PaymentMethod[] {
  return offeredOptions(enabled).map((o) => o.method);
}

export function paymentOptionFor(method: PaymentMethod): PaymentOption {
  return (
    PAYMENT_OPTIONS.find((o) => o.method === method) ??
    (PAYMENT_OPTIONS[0] as PaymentOption)
  );
}
