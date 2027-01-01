import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal } from "@/lib/gateway/session";
import { quoteUndo, retryUndoBooking } from "@/lib/gateway/undos";

import { quoteUndoAction, retryUndoBookingAction } from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/undos", () => ({
  retryUndoBooking: vi.fn(),
  quoteUndo: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));

const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "m", name: "m", scopes });

beforeEach(() => {
  vi.clearAllMocks();
  as("refund.decide", "return.decide", "payment.refund");
});

const quote = {
  asked: 10000,
  money: 10000,
  xu: 0,
  goodsLeft: 20000,
  shippingLeft: 0,
  cash: false,
};

describe("retryUndoBookingAction", () => {
  it("asks for refund.decide", async () => {
    as("return.view", "refund.view", "return.decide");
    expect((await retryUndoBookingAction("u-1")).ok).toBe(false);
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(retryUndoBookingAction("u-1")).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(retryUndoBooking).not.toHaveBeenCalled();
  });

  it("sends the undo and reads the lists again", async () => {
    vi.mocked(retryUndoBooking).mockResolvedValue({ status: "ok" });
    expect(await retryUndoBookingAction("u-1")).toEqual({
      ok: true,
      data: { message: "Đã gửi lại khoản hoàn sang thanh toán." },
    });
    expect(retryUndoBooking).toHaveBeenCalledWith("u-1");
    expect(revalidatePath).toHaveBeenCalledWith("/admin/undos");
    expect(revalidatePath).toHaveBeenCalledWith(
      "/admin/orders/[orderId]",
      "page",
    );
  });

  it.each([
    ["not_repeatable", "Không gửi lại được khoản hoàn này. Hãy báo kỹ thuật."],
    ["forbidden", "Bạn không có quyền thực hiện thao tác này."],
    ["not_found", "Không tìm thấy khoản hoàn này."],
    [
      "unavailable",
      "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
    ],
  ] as const)("claims nothing when the answer is %s", async (status, error) => {
    vi.mocked(retryUndoBooking).mockResolvedValue({ status });
    expect(await retryUndoBookingAction("u-1")).toEqual({ ok: false, error });
    expect(revalidatePath).toHaveBeenCalledWith("/admin/undos");
  });

  it("sends no empty id", async () => {
    expect((await retryUndoBookingAction("")).ok).toBe(false);
    expect(retryUndoBooking).not.toHaveBeenCalled();
  });
});

describe("quoteUndoAction", () => {
  it("asks for the right of the call that it previews", async () => {
    as("return.view", "payment.view");
    for (const ask of [
      { orderId: "o-1", returnId: "r-1" },
      { orderId: "o-1", goods: 0, shipping: 0 },
    ]) {
      expect(await quoteUndoAction(ask)).toEqual({ status: "unavailable" });
    }
    expect(quoteUndo).not.toHaveBeenCalled();
  });

  it("refuses wrong values before a call", async () => {
    for (const ask of [
      { orderId: "", returnId: "r-1" },
      { orderId: "o-1", returnId: "" },
      { orderId: "o-1", goods: -1, shipping: 0 },
      { orderId: "o-1", goods: 0, shipping: 1.5 },
    ]) {
      expect(await quoteUndoAction(ask)).toEqual({ status: "unavailable" });
    }
    expect(quoteUndo).not.toHaveBeenCalled();
  });

  it("passes the quote on", async () => {
    vi.mocked(quoteUndo).mockResolvedValue({ status: "ok", quote });
    expect(await quoteUndoAction({ orderId: "o-1", returnId: "r-1" })).toEqual({
      status: "ok",
      quote,
    });
  });

  it.each([
    [
      { reason: "REFUND_ABOVE_REST", goodsLeft: 97000, shippingLeft: 32000 },
      "Chỉ còn hoàn được 97.000đ tiền hàng và 32.000đ phí vận chuyển. Phần đang có yêu cầu trả hàng (đơn tiền mặt: cả yêu cầu đã từ chối) không tính vào đây.",
    ],
    [
      { reason: "CANCEL_ORDER_INSTEAD", goodsLeft: 0, shippingLeft: 0 },
      "Đơn chưa gửi và sẽ không còn gì. Hãy hủy đơn.",
    ],
    [
      { reason: "", goodsLeft: 0, shippingLeft: 0 },
      "Đơn hàng không còn hoàn được khoản này. Hãy kiểm tra lại đơn.",
    ],
  ])("names why a quote is refused: %o", async (refusal, error) => {
    vi.mocked(quoteUndo).mockResolvedValue({ status: "refused", ...refusal });
    expect(
      await quoteUndoAction({ orderId: "o-1", goods: 1, shipping: 0 }),
    ).toEqual({ status: "refused", error });
  });

  it("sends an expired session to the login", async () => {
    vi.mocked(quoteUndo).mockResolvedValue({ status: "unauthenticated" });
    await expect(
      quoteUndoAction({ orderId: "o-1", returnId: "r-1" }),
    ).rejects.toThrow("NEXT_REDIRECT");
  });
});
