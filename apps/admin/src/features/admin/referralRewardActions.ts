"use server";

import { read } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { requirePermission } from "@/lib/gateway/permission";
import {
  type RewardDecision,
  resolveHeldReward,
} from "@/lib/gateway/referralRewards";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { rewardNoteError } from "./domain/referralRewardParams";

export type ResolveRewardActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PATH = "/admin/referrals";
const INVALID = "Dữ liệu không hợp lệ; thưởng không thay đổi.";

const DONE: Record<RewardDecision, string> = {
  RELEASE: "Đã duyệt. Thưởng được trả ở lượt kế tiếp, theo giới hạn mỗi ngày.",
  VOID: "Đã hủy thưởng.",
};

const fail = (error: string): ResolveRewardActionResult => ({
  ok: false,
  error,
});

export async function resolveReferralRewardAction(
  rewardId: string,
  decision: RewardDecision,
  note: string,
): Promise<ResolveRewardActionResult> {
  const { principal, allowed } = requirePermission("referral.decide");
  if (!principal) redirectGuestToLogin(PATH);
  if (!allowed) return fail(NO_PERMISSION);
  if (!rewardId || !(decision in DONE) || typeof note !== "string") {
    return fail(INVALID);
  }
  const refusal = rewardNoteError(note);
  if (refusal) return fail(refusal);

  const { status, words } = read(
    await resolveHeldReward(rewardId, decision, note.trim()),
  );
  if (words) {
    revalidatePath(PATH);
    return fail(words);
  }
  switch (status) {
    case "ok":
      revalidatePath(PATH);
      return { ok: true, message: DONE[decision] };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(NO_PERMISSION);
    case "not_found":
      return fail("Thưởng này không còn tồn tại.");
    case "failed_precondition":
      revalidatePath(PATH);
      return fail("Thưởng này đã được xử lý.");
    case "invalid":
      return fail(INVALID);
    default:
      return fail(
        "Chưa ghi được nhật ký kiểm toán nên thao tác chưa được thực hiện. Vui lòng thử lại sau.",
      );
  }
}
