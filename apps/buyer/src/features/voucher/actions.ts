"use server";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import {
  type VoucherPreview,
  previewVoucher,
  saveVoucher,
  unsaveVoucher,
} from "@/lib/gateway/promotion";
import { Code } from "@connectrpc/connect";
import { codeOf } from "@fe-platform/contract/errors";
import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";
import { SESSION_EXPIRED } from "@fe-platform/contract/views/access";
import { refusalText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

const VOUCHERS_PATH = "/vouchers";

function saveError(err: unknown): string {
  const refusal = refusalText(err, "buyer");
  if (refusal) return refusal;
  switch (codeOf(err)) {
    case Code.FailedPrecondition:
    case Code.NotFound:
      return "Voucher này không còn áp dụng nên không lưu được.";
    case Code.Unauthenticated:
      return SESSION_EXPIRED;
    default:
      return "Chưa cập nhật được voucher đã lưu. Vui lòng thử lại.";
  }
}

async function change(call: () => Promise<void>): Promise<ActionResult> {
  try {
    await call();
  } catch (err) {
    return fail(saveError(err));
  }
  revalidatePath(VOUCHERS_PATH);
  return ok();
}

export async function saveVoucherAction(
  voucherId: string,
): Promise<ActionResult> {
  return change(() => saveVoucher(voucherId));
}

export async function unsaveVoucherAction(
  voucherId: string,
): Promise<ActionResult> {
  return change(() => unsaveVoucher(voucherId));
}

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
