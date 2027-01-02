"use server";

import { Code } from "@connectrpc/connect";
import { codeOf } from "@fe-platform/contract/errors";
import { errorText, refusalText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";

import { type ActionResult, fail, ok } from "@/lib/action-result";
import { createReview, markReviewHelpful } from "@/lib/gateway/reviews";

const SESSION_EXPIRED = "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.";
const ORDERS_HINT = "Vui lòng đánh giá từ trang Đơn hàng của tôi.";

function createErrorMessage(err: unknown): string {
  const refusal = refusalText(err, "buyer");
  if (refusal) return refusal;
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
  } catch (err) {
    return fail(errorText(err, "buyer"));
  }
}
