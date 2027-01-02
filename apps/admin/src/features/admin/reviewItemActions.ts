"use server";

import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { isReason, noteError } from "@/domain/reasonCodes";
import { resolveReviewItem } from "@/lib/gateway/eval";
import { requirePermission } from "@/lib/gateway/permission";
import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { ReviewRejectReason } from "@fe-platform/contract/platform/eval/v1/eval_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

export type ResolveReviewItemActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PATH = "/admin/listings";
const PERM = NO_PERMISSION;

const fail = (error: string): ResolveReviewItemActionResult => ({
  ok: false,
  error,
});

export async function resolveReviewItemAction(
  itemId: string,
  verdict: "pass" | "fail",
  code: ReviewRejectReason,
  note: string,
): Promise<ResolveReviewItemActionResult> {
  const { principal, allowed } = requirePermission("eval.admin");
  if (!principal) redirectGuestToLogin(PATH);
  if (!allowed) return fail(PERM);
  if (!itemId || (verdict !== "pass" && verdict !== "fail")) {
    return fail("Dữ liệu không hợp lệ; mục không thay đổi.");
  }

  const rejected = verdict === "fail";
  if (rejected) {
    if (!isReason(ReviewRejectReason, code)) {
      return fail("Dữ liệu không hợp lệ; mục không thay đổi.");
    }
    const invalid = noteError(
      note,
      code === ReviewRejectReason.OTHER,
      FIELD_LIMITS["eval.review_note"].max,
    );
    if (invalid) return fail(invalid);
  }

  let res: Awaited<ReturnType<typeof resolveReviewItem>>;
  try {
    res = await resolveReviewItem({
      itemId,
      verdict,
      reasonCode: rejected ? code : ReviewRejectReason.UNSPECIFIED,
      reason: rejected ? note.trim() : "",
    });
  } catch {
    res = { status: "unavailable" };
  }
  switch (res.status) {
    case "ok":
      revalidatePath(PATH);
      return {
        ok: true,
        message: verdict === "pass" ? "Đã duyệt." : "Đã từ chối.",
      };
    case "failed_precondition":
    case "not_found":
      revalidatePath(PATH);
      return { ok: true, message: res.words ?? "Mục đã được xử lý" };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(PERM);
    case "invalid":
      return fail(res.words ?? "Dữ liệu không hợp lệ; mục không thay đổi.");
    default:
      return fail("Chưa xử lý được mục này. Vui lòng thử lại sau.");
  }
}
