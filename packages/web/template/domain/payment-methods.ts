import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

export function paymentOptions(
  offered: readonly PaymentMethod[],
): { value: string; label: string }[] {
  return offered.map((v) => ({
    value: String(v),
    label: labelOf("paymentMethod", PaymentMethod[v], "en"),
  }));
}

export function parsePaymentMethod(
  raw: FormDataEntryValue | null,
  offered: readonly PaymentMethod[],
): PaymentMethod {
  return offered.find((v) => String(v) === raw) ?? PaymentMethod.UNSPECIFIED;
}
