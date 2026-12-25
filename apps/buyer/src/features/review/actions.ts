"use server";

import { Code } from "@connectrpc/connect";
import { codeOf, errorReason } from "@fe-platform/contract/errors";
import { revalidatePath } from "next/cache";

import {
  type ActionResult,
  GENERIC_ERROR_MESSAGE,
  fail,
  ok,
} from "@/lib/action-result";
import { createReview, markReviewHelpful } from "@/lib/gateway/reviews";

const SESSION_EXPIRED = "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.";
const TEXT_REFUSED =
  "Đánh giá không được chứa số điện thoại, đường link, email hoặc từ ngữ thô tục.";
const ORDERS_HINT = "Vui lòng đánh giá từ trang Đơn hàng của tôi.";

function createErrorMessage(err: unknown): string {
  if (errorReason(err, "engagement") === "REVIEW_TEXT_REFUSED") {
    return TEXT_REFUSED;
  }
  switch (codeOf(err)) {
    case Code.AlreadyExists:
      return "Bạn đã đánh giá sản phẩm này cho đơn hàng này.";
    case Code.FailedPrecondition:
      return "Chỉ có thể đánh giá sản phẩm trong đơn hàng đã hoàn thành của chính bạn.";
    case Code.Unavailable:
      return "Chưa xác minh được đơn hàng của bạn. Vui lòng thử lại sau.";
    case Code.InvalidArgument:
      return ORDERS_HINT;
    case Code.Unauthenticated:
      return SESSION_EXPIRED;
    default:
      return "Gửi đánh giá thất bại.";
  }
}

export async function createReviewAction(
  listingId: string,
  rating: number,
  comment: string,
  orderId?: string,
  mediaUrls: string[] = [],
): Promise<ActionResult> {
  if (!orderId) return fail(ORDERS_HINT);
  try {
    await createReview(listingId, rating, comment, orderId, mediaUrls);
    revalidatePath(`/listing/${listingId}`);
    revalidatePath("/account/orders");
    return ok();
  } catch (err: unknown) {
    return fail(createErrorMessage(err));
  }
}

export async function markReviewHelpfulAction(
  reviewId: string,
  listingId: string,
): Promise<ActionResult<{ helpfulCount: number }>> {
  try {
    const helpfulCount = await markReviewHelpful(reviewId);
    revalidatePath(`/listing/${listingId}`);
    return ok({ helpfulCount });
  } catch {
    return fail(GENERIC_ERROR_MESSAGE);
  }
}
