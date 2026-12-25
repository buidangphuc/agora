"use server";

import { type VoucherPreview, previewVoucher } from "@/lib/gateway/promotion";
import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";

/**
 * Server Action: preview a voucher's discount at checkout through the gateway
 * (promotion ValidateAndReserve). Never throws to the client — an invalid
 * or unknown code comes back as { valid:false, refusal }.
 */
export async function previewVoucherAction(
  code: string,
  cartSubtotal: number,
  sellerId?: string,
): Promise<VoucherPreview> {
  if (!code.trim()) {
    return {
      valid: false,
      refusal: VoucherRefusal.CODE_REQUIRED,
      discountAmount: 0,
      voucherId: "",
    };
  }
  return previewVoucher(code, cartSubtotal, sellerId);
}
