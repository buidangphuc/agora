import { VoucherRefusal } from "../generated/platform/promotion/v1/voucher_refusal_pb";
import { type Language, labelOf } from "./labels";
import { formatMoney } from "./money";
import { phrase } from "./phrases";

export function voucherRefusalText(
  refusal: VoucherRefusal,
  language: Language = "vi",
  minSpend = 0,
): string {
  if (refusal === VoucherRefusal.BELOW_MIN_SPEND && minSpend > 0) {
    return phrase("VOUCHER_MIN_SPEND", language, {
      minSpend: formatMoney(minSpend, language),
    });
  }
  return labelOf("voucherRefusal", VoucherRefusal[refusal], language);
}
