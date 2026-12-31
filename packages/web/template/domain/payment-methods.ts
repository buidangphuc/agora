import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

const LABELS: Partial<Record<PaymentMethod, string>> = {
  [PaymentMethod.COD]: "Cash on delivery",
  [PaymentMethod.MOCK_MOMO]: "E-wallet (test)",
  [PaymentMethod.MOCK_BANK]: "Bank transfer (test)",
  [PaymentMethod.MOCK_CARD]: "Card (test)",
};

export function paymentOptions(
  offered: readonly PaymentMethod[],
): { value: string; label: string }[] {
  return offered.map((v) => ({
    value: String(v),
    label: LABELS[v] ?? PaymentMethod[v] ?? String(v),
  }));
}

export function parsePaymentMethod(
  raw: FormDataEntryValue | null,
  offered: readonly PaymentMethod[],
): PaymentMethod {
  return offered.find((v) => String(v) === raw) ?? PaymentMethod.UNSPECIFIED;
}
