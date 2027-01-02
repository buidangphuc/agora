"use server";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import {
  type ModerationDecisionName,
  moderateListing,
} from "@/lib/gateway/moderation";
import { requirePermission } from "@/lib/gateway/permission";
import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { DECISION_REASONS } from "@fe-platform/contract/views/moderation";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type ModerateListingActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string; code?: "not_found" };

const PATH = "/admin/listings";
const MAX_NOTE = 500;

const fail = (error: string): ModerateListingActionResult => ({
  ok: false,
  error,
});

const DONE: Record<ModerationDecisionName, string> = {
  approve: "Đã duyệt tin đăng.",
  reject: "Đã từ chối tin đăng.",
  ban: "Đã khóa tin đăng.",
};

const PERM = NO_PERMISSION;

export async function moderateListingAction(
  listingId: string,
  decision: ModerationDecisionName,
  reason: ModerationReason,
  note: string,
): Promise<ModerateListingActionResult> {
  const { principal, allowed } = requirePermission("moderation.decide");
  if (!principal) redirectGuestToLogin(PATH);
  if (!allowed) return fail(PERM);

  const trimmedNote = note.trim();
  if (!listingId || !(decision in DONE)) {
    return fail("Dữ liệu không hợp lệ; tin đăng không thay đổi.");
  }
  const given = decision === "approve" ? ModerationReason.UNSPECIFIED : reason;
  if (decision !== "approve" && !DECISION_REASONS.includes(reason))
    return fail("Vui lòng chọn lý do.");
  if (trimmedNote.length > MAX_NOTE) return fail("Ghi chú tối đa 500 ký tự.");

  let res: Awaited<ReturnType<typeof moderateListing>>;
  try {
    res = await moderateListing(listingId, decision, given, trimmedNote);
  } catch {
    res = { status: "unavailable" };
  }
  if ("words" in res && res.words) return fail(res.words);
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      revalidatePath("/admin/reports");
      return { ok: true, message: DONE[decision] };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(PERM);
    case "not_found":
      return {
        ok: false,
        code: "not_found",
        error: "Tin đăng không còn tồn tại.",
      };
    case "failed_precondition":
      return fail(
        "Trạng thái hiện tại của tin đăng không cho phép thao tác này.",
      );
    case "invalid":
      return fail("Dữ liệu không hợp lệ; tin đăng không thay đổi.");
    default:
      return fail(
        "Chưa ghi được nhật ký kiểm toán nên thao tác chưa được thực hiện. Vui lòng thử lại sau.",
      );
  }
}
