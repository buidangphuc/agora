"use server";

import { read } from "@/lib/gateway/words";
import { NO_PERMISSION } from "@fe-platform/contract/views/access";
import { revalidatePath } from "next/cache";

import { requirePermission } from "@/lib/gateway/permission";
import { hideReview, unhideReview } from "@/lib/gateway/reviews";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { isReason, noteError } from "@/domain/reasonCodes";
import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import {
  HideReviewReason,
  UnhideReviewReason,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";

export type ReviewActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PATH = "/admin/reviews";
const PERM = NO_PERMISSION;
const REFUSED = "Dữ liệu không hợp lệ; đánh giá không thay đổi.";

const fail = (error: string): ReviewActionResult => ({ ok: false, error });

async function moderate(
  reviewId: string,
  code: number,
  note: string,
  codes: Record<number, string>,
  other: number,
  call: (
    reviewId: string,
    code: number,
    note: string,
  ) => ReturnType<typeof hideReview>,
  done: string,
  failed: string,
): Promise<ReviewActionResult> {
  const { principal, allowed } = requirePermission("review.hide");
  if (!principal) return redirectGuestToLogin(PATH);
  if (!allowed) return fail(PERM);
  if (
    typeof reviewId !== "string" ||
    !reviewId ||
    typeof note !== "string" ||
    !isReason(codes, code)
  ) {
    return fail(REFUSED);
  }
  const invalid = noteError(
    note,
    code === other,
    FIELD_LIMITS["engagement.moderation_note"].max,
  );
  if (invalid) return fail(invalid);

  const { status, words } = read(await call(reviewId, code, note.trim()));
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
  code: HideReviewReason,
  note: string,
): Promise<ReviewActionResult> {
  return moderate(
    reviewId,
    code,
    note,
    HideReviewReason,
    HideReviewReason.OTHER,
    hideReview,
    "Đã ẩn đánh giá.",
    "Chưa ẩn được đánh giá. Vui lòng thử lại sau.",
  );
}

export async function unhideReviewAction(
  reviewId: string,
  code: UnhideReviewReason,
  note: string,
): Promise<ReviewActionResult> {
  return moderate(
    reviewId,
    code,
    note,
    UnhideReviewReason,
    UnhideReviewReason.OTHER,
    unhideReview,
    "Đã hiện lại đánh giá.",
    "Chưa hiện lại được đánh giá. Vui lòng thử lại sau.",
  );
}
