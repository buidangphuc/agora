"use server";

import { Code } from "@connectrpc/connect";
import { codeOf } from "@fe-platform/contract/errors";
import { SESSION_EXPIRED } from "@fe-platform/contract/views/access";
import { refusalText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import { replyToReview } from "@/lib/gateway/reviews";

import { REPLY_MAX } from "./domain";

function refusal(err: unknown): string {
  const words = refusalText(err, "seller");
  if (words) return words;
  switch (codeOf(err)) {
    case Code.AlreadyExists:
      return "Đánh giá này đã có phản hồi của shop.";
    case Code.PermissionDenied:
      return "Chỉ người bán của đơn hàng này được phản hồi.";
    case Code.NotFound:
      return "Đánh giá không còn hiển thị.";
    case Code.Unauthenticated:
      return SESSION_EXPIRED;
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
