"use server";

import { read } from "@/lib/gateway/words";
import { revalidatePath } from "next/cache";

import { requirePermission } from "@/lib/gateway/permission";
import { hideReview, unhideReview } from "@/lib/gateway/reviews";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { hideReasonError, unhideReasonError } from "./domain/reviewParams";

export type ReviewActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PATH = "/admin/reviews";
const PERM = "Bạn không có quyền thực hiện thao tác này.";
const REFUSED = "Dữ liệu không hợp lệ; đánh giá không thay đổi.";

const fail = (error: string): ReviewActionResult => ({ ok: false, error });

async function moderate(
  reviewId: string,
  reason: string,
  reasonError: (reason: string) => string | null,
  call: typeof hideReview,
  done: string,
  failed: string,
): Promise<ReviewActionResult> {
  const { principal, allowed } = requirePermission("review.hide");
  if (!principal) return redirectGuestToLogin(PATH);
  if (!allowed) return fail(PERM);
  if (typeof reviewId !== "string" || !reviewId || typeof reason !== "string") {
    return fail(REFUSED);
  }
  const invalid = reasonError(reason);
  if (invalid) return fail(invalid);

  const { status, words } = read(await call(reviewId, reason.trim()));
  if (words) return fail(words);
  switch (status) {
    case "ok":
      revalidatePath(PATH);
      return { ok: true, message: done };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(PERM);
    case "not_found":
      return fail("Đánh giá không còn tồn tại.");
    case "invalid":
      return fail(REFUSED);
    default:
      return fail(failed);
  }
}

export async function hideReviewAction(
  reviewId: string,
  reason: string,
): Promise<ReviewActionResult> {
  return moderate(
    reviewId,
    reason,
    hideReasonError,
    hideReview,
    "Đã ẩn đánh giá.",
    "Chưa ẩn được đánh giá. Vui lòng thử lại sau.",
  );
}

export async function unhideReviewAction(
  reviewId: string,
  reason: string,
): Promise<ReviewActionResult> {
  return moderate(
    reviewId,
    reason,
    unhideReasonError,
    unhideReview,
    "Đã hiện lại đánh giá.",
    "Chưa hiện lại được đánh giá. Vui lòng thử lại sau.",
  );
}
