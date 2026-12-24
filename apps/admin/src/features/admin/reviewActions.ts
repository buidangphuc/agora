"use server";

import { revalidatePath } from "next/cache";

import { hideReview } from "@/lib/gateway/reviews";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { hideReasonError } from "./domain/reviewParams";

export type HideReviewActionResult =
  | { ok: true; message: string }
  | { ok: false; error: string };

const PATH = "/admin/reviews";
const PERM = "Bạn không có quyền thực hiện thao tác này.";
const REFUSED = "Dữ liệu không hợp lệ; đánh giá không thay đổi.";

const fail = (error: string): HideReviewActionResult => ({ ok: false, error });

export async function hideReviewAction(
  reviewId: string,
  reason: string,
): Promise<HideReviewActionResult> {
  const principal = getPrincipal();
  if (!principal) return redirectGuestToLogin(PATH);
  if (!principal.scopes.includes("admin")) return fail(PERM);
  if (typeof reviewId !== "string" || !reviewId || typeof reason !== "string") {
    return fail(REFUSED);
  }
  const invalid = hideReasonError(reason);
  if (invalid) return fail(invalid);

  switch (await hideReview(reviewId, reason.trim())) {
    case "ok":
      revalidatePath(PATH);
      return { ok: true, message: "Đã ẩn đánh giá." };
    case "unauthenticated":
      return redirectGuestToLogin(PATH);
    case "forbidden":
      return fail(PERM);
    case "not_found":
      return fail("Đánh giá không còn tồn tại.");
    case "invalid":
      return fail(REFUSED);
    default:
      return fail("Chưa ẩn được đánh giá. Vui lòng thử lại sau.");
  }
}
