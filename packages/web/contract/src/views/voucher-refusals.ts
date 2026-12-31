import { VoucherRefusal } from "../generated/platform/promotion/v1/voucher_refusal_pb";
import { type Language, labelOf } from "./labels";

export function voucherRefusalText(
  refusal: VoucherRefusal,
  language?: Language,
): string {
  return labelOf("voucherRefusal", VoucherRefusal[refusal], language);
}
