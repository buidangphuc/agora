"use server";

import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";

import {
  type ActionResult,
  GENERIC_ERROR_MESSAGE,
  fail,
  ok,
} from "@/lib/action-result";
import { errorReason } from "@fe-platform/contract/errors";
import { getMyReferral, redeemReferral } from "@/lib/gateway/referral";
import { createShareLink, deleteShareLink } from "@/lib/gateway/sharing";
import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";

const INVITE_LINK_ERROR = "Không tạo được link mời. Vui lòng thử lại.";
const CODE_NOT_FOUND = "Mã giới thiệu không tồn tại.";
const REFERRAL_REFUSALS = new Map([
  ["SELF_REFERRAL", "Bạn không thể dùng mã giới thiệu của chính mình."],
  ["ALREADY_REDEEMED", "Bạn đã nhập mã giới thiệu trước đó."],
  [
    "NOT_ELIGIBLE",
    "Chỉ tài khoản mới chưa có đơn hàng hoàn tất mới được nhập mã giới thiệu.",
  ],
  ["REFERRER_CAPPED", "Mã giới thiệu này đã đạt giới hạn phần thưởng."],
]);
const REDEEM_REFUSED =
  "Không thể nhập mã: tài khoản đã quá 7 ngày, đã có đơn hoàn thành, đã nhập mã hoặc mã là của chính bạn.";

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
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      return fail(
        REFERRAL_REFUSALS.get(errorReason(err, "referral")) ?? REDEEM_REFUSED,
      );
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
    if (err instanceof ConnectError && err.code === Code.NotFound) {
      return fail("Link này không còn tồn tại.");
    }
    if (err instanceof ConnectError && err.code === Code.FailedPrecondition) {
      return fail("Không thể xóa link mời, vì bạn bè có thể đang dùng.");
    }
    return fail(GENERIC_ERROR_MESSAGE);
  }
}
