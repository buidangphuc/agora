"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { refusalText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import {
  type ActionResult,
  GENERIC_ERROR_MESSAGE,
  fail,
  ok,
} from "@/lib/action-result";
import { getMyReferral, redeemReferral } from "@/lib/gateway/referral";
import { createShareLink, deleteShareLink } from "@/lib/gateway/sharing";
import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";

const INVITE_LINK_ERROR = "Không tạo được link mời. Vui lòng thử lại.";
const CODE_NOT_FOUND = "Mã giới thiệu không tồn tại.";
const REDEEM_REFUSED =
  "Không thể nhập mã: tài khoản không còn mới, đã có đơn hoàn thành, đã nhập mã hoặc mã là của chính bạn.";

export async function createReferralInviteLinkAction(): Promise<
  ActionResult<{ shortCode: string }>
> {
  try {
    const { code } = await getMyReferral();
    if (!code) return fail(INVITE_LINK_ERROR);
    const shortCode = await createShareLink(ShareTargetType.REFERRAL, code, {
      utm_source: "referral",
      utm_medium: "invite",
    });
    return ok({ shortCode });
  } catch {
    return fail(INVITE_LINK_ERROR);
  }
}

export async function redeemReferralAction(
  code: string,
): Promise<ActionResult> {
  if (!code.trim()) {
    return fail("Vui lòng nhập mã giới thiệu.");
  }
  try {
    await redeemReferral(code);
    revalidatePath("/account/referral");
    return ok();
  } catch (err: unknown) {
    const refusal = refusalText(err, "buyer");
    if (refusal) return fail(refusal);
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      return fail(REDEEM_REFUSED);
    }
    if (err instanceof ConnectError && err.code === Code.NotFound) {
      return fail(CODE_NOT_FOUND);
    }
    return fail(GENERIC_ERROR_MESSAGE);
  }
}

export async function deleteShareLinkAction(
  shortCode: string,
): Promise<ActionResult> {
  try {
    await deleteShareLink(shortCode);
    revalidatePath("/account/referral");
    return ok();
  } catch (err: unknown) {
    const refusal = refusalText(err, "buyer");
    if (refusal) return fail(refusal);
    if (err instanceof ConnectError && err.code === Code.NotFound) {
      return fail("Link này không còn tồn tại.");
    }
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      return fail("Không thể xóa link mời, vì bạn bè có thể đang dùng.");
    }
    return fail(GENERIC_ERROR_MESSAGE);
  }
}
