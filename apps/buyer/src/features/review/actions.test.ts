import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { reasonText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { createReview, markReviewHelpful } from "@/lib/gateway/reviews";

import { createReviewAction, markReviewHelpfulAction } from "./actions";

vi.mock("@/lib/gateway/reviews", () => ({
  createReview: vi.fn(),
  markReviewHelpful: vi.fn(),
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => vi.clearAllMocks());

describe("createReviewAction", () => {
  it("creates the review, revalidates the listing and orders, and returns ok", async () => {
    vi.mocked(createReview).mockResolvedValue({} as never);
    const res = await createReviewAction("l1", 5, "great", "o1");
    expect(createReview).toHaveBeenCalledWith("l1", 5, "great", "o1", []);
    expect(revalidatePath).toHaveBeenCalledWith("/listing/l1");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders");
    expect(res).toEqual({ ok: true });
  });

  it("maps AlreadyExists", async () => {
    vi.mocked(createReview).mockRejectedValue(
      new ConnectError("dup row 42", Code.AlreadyExists),
    );
    const res = await createReviewAction("l1", 5, "x", "o1");
    expect(res).toEqual({
      ok: false,
      error: "Bạn đã đánh giá sản phẩm này cho đơn hàng này.",
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("maps FailedPrecondition", async () => {
    vi.mocked(createReview).mockRejectedValue(
      new ConnectError("order not completed", Code.FailedPrecondition),
    );
    const res = await createReviewAction("l1", 5, "x", "o1");
    expect(res).toEqual({
      ok: false,
      error:
        "Chỉ có thể đánh giá sản phẩm trong đơn hàng đã hoàn thành của chính bạn.",
    });
  });

  it("maps Unavailable", async () => {
    vi.mocked(createReview).mockRejectedValue(
      new ConnectError("order down", Code.Unavailable),
    );
    const res = await createReviewAction("l1", 5, "x", "o1");
    expect(res).toEqual({
      ok: false,
      error: "Chưa xác minh được đơn hàng của bạn. Vui lòng thử lại sau.",
    });
  });

  it("maps InvalidArgument to the orders-page hint", async () => {
    vi.mocked(createReview).mockRejectedValue(
      new ConnectError("order_id required", Code.InvalidArgument),
    );
    const res = await createReviewAction("l1", 5, "x", "o1");
    expect(res).toEqual({
      ok: false,
      error: "Vui lòng đánh giá từ trang Đơn hàng của tôi.",
    });
  });

  it("explains a refused review text", async () => {
    vi.mocked(createReview).mockRejectedValue(
      new ConnectError("refused", Code.InvalidArgument, undefined, [
        new ErrorInfo({ domain: "engagement", reason: "REVIEW_TEXT_REFUSED" }),
      ]),
    );
    const res = await createReviewAction("l1", 5, "gọi 0912345678", "o1");
    expect(res).toEqual({
      ok: false,
      error: reasonText("engagement/REVIEW_TEXT_REFUSED", "buyer"),
    });
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it("maps Unauthenticated on create", async () => {
    vi.mocked(createReview).mockRejectedValue(
      new ConnectError("no token", Code.Unauthenticated),
    );
    const res = await createReviewAction("l1", 5, "x", "o1");
    expect(res).toEqual({
      ok: false,
      error: "Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại.",
    });
  });

  it.each([undefined, ""])(
    "rejects an empty order id locally (%j)",
    async (orderId) => {
      const res = await createReviewAction("l1", 5, "x", orderId);
      expect(res).toEqual({
        ok: false,
        error: "Vui lòng đánh giá từ trang Đơn hàng của tôi.",
      });
      expect(createReview).not.toHaveBeenCalled();
      expect(revalidatePath).not.toHaveBeenCalled();
    },
  );

  it.each([
    ["non-Connect error", new Error("ECONNRESET")],
    ["other Connect code", new ConnectError("ECONNRESET", Code.Internal)],
    ["non-Error rejection", "ECONNRESET"],
  ])("falls back to a generic message (%s)", async (_n, err) => {
    vi.mocked(createReview).mockRejectedValue(err);
    const res = await createReviewAction("l1", 3, "meh", "o1");
    expect(res).toEqual({ ok: false, error: "Gửi đánh giá thất bại." });
    expect(JSON.stringify(res)).not.toContain("ECONNRESET");
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("markReviewHelpfulAction", () => {
  it("returns the new count and revalidates the listing page", async () => {
    vi.mocked(markReviewHelpful).mockResolvedValue(7);
    const res = await markReviewHelpfulAction("r1", "L");
    expect(markReviewHelpful).toHaveBeenCalledWith("r1");
    expect(revalidatePath).toHaveBeenCalledWith("/listing/L");
    expect(res).toEqual({ ok: true, data: { helpfulCount: 7 } });
  });

  it("returns error when the vote is rejected", async () => {
    vi.mocked(markReviewHelpful).mockRejectedValue(new Error("already voted"));
    const res = await markReviewHelpfulAction("r1", "L");
    expect(res).toEqual({ ok: false, error: GENERIC });
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});
