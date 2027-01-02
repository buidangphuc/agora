import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { reasonText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { replyToReview } from "@/lib/gateway/reviews";

import { replyToReviewAction } from "./actions";

vi.mock("@/lib/gateway/reviews", () => ({ replyToReview: vi.fn() }));

beforeEach(() => vi.clearAllMocks());

describe("replyToReviewAction", () => {
  it("sends the reply and reads the page again", async () => {
    vi.mocked(replyToReview).mockResolvedValue(undefined);
    expect(await replyToReviewAction("l-1", "r1", " Cảm ơn ")).toEqual({
      ok: true,
    });
    expect(replyToReview).toHaveBeenCalledWith("r1", "Cảm ơn");
    expect(revalidatePath).toHaveBeenCalledWith("/seller/l-1/reviews");
  });

  it.each([
    ["", "Vui lòng nhập nội dung phản hồi."],
    ["a".repeat(501), "Phản hồi tối đa 500 ký tự."],
  ])("refuses a reply outside 1 to 500 characters", async (body, error) => {
    expect(await replyToReviewAction("l-1", "r1", body)).toEqual({
      ok: false,
      error,
    });
    expect(replyToReview).not.toHaveBeenCalled();
  });

  const refused = new ConnectError("x", Code.InvalidArgument, undefined, [
    new ErrorInfo({ domain: "engagement", reason: "REVIEW_TEXT_REFUSED" }),
  ]);
  it.each([
    [refused, reasonText("engagement/REVIEW_TEXT_REFUSED", "seller")],
    [
      new ConnectError("x", Code.AlreadyExists),
      "Đánh giá này đã có phản hồi của shop.",
    ],
    [
      new ConnectError("x", Code.PermissionDenied),
      "Chỉ người bán của đơn hàng này được phản hồi.",
    ],
    [new ConnectError("x", Code.NotFound), "Đánh giá không còn hiển thị."],
    [
      new ConnectError("x", Code.Unauthenticated),
      "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",
    ],
    [
      new Error("10.0.0.7:5432"),
      "Chưa gửi được phản hồi. Vui lòng thử lại sau.",
    ],
  ])("explains each refusal", async (err, error) => {
    vi.mocked(replyToReview).mockRejectedValue(err);
    expect(await replyToReviewAction("l-1", "r1", "Cảm ơn")).toEqual({
      ok: false,
      error,
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});
