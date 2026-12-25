"use server";

import { Code } from "@connectrpc/connect";
import { codeOf, errorReason } from "@fe-platform/contract/errors";
import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import { replyToReview } from "@/lib/gateway/reviews";

import { REPLY_MAX } from "./domain";

function refusal(err: unknown): string {
  if (errorReason(err, "engagement") === "REVIEW_TEXT_REFUSED") {
    return "Phản hồi không được chứa số điện thoại, đường link, email hoặc từ ngữ thô tục.";
  }
  switch (codeOf(err)) {
    case Code.AlreadyExists:
      return "Đánh giá này đã có phản hồi của shop.";
    case Code.PermissionDenied:
      return "Chỉ người bán của đơn hàng này được phản hồi.";
    case Code.NotFound:
      return "Đánh giá không còn hiển thị.";
    case Code.Unauthenticated:
      return "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.";
    default:
      return "Chưa gửi được phản hồi. Vui lòng thử lại sau.";
  }
}

export async function replyToReviewAction(
  listingId: string,
  reviewId: string,
  body: string,
): Promise<ActionResult> {
  const text = body.trim();
  if (!text) return fail("Vui lòng nhập nội dung phản hồi.");
  if ([...text].length > REPLY_MAX) {
    return fail(`Phản hồi tối đa ${REPLY_MAX} ký tự.`);
  }
  try {
    await replyToReview(reviewId, text);
  } catch (err) {
    return fail(refusal(err));
  }
  revalidatePath(`/seller/${listingId}/reviews`);
  return ok();
}
