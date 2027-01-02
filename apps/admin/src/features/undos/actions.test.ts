import {
  CaseCloseReason,
  UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listOrderDisputes } from "@/lib/gateway/disputes";
import { getPrincipal } from "@/lib/gateway/session";
import {
  closeDisputeHold,
  quoteUndo,
  retryUndoBooking,
} from "@/lib/gateway/undos";

import {
  closeDisputeHoldAction,
  findDisputeOfHoldAction,
  quoteUndoAction,
  retryUndoBookingAction,
} from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/undos", () => ({
  retryUndoBooking: vi.fn(),
  quoteUndo: vi.fn(),
  closeDisputeHold: vi.fn(),
}));
vi.mock("@/lib/gateway/disputes", () => ({ listOrderDisputes: vi.fn() }));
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
  goods: 0,
  shipping: 0,
  platformVoucher: 0,
  channel: UndoChannel.UNSPECIFIED,
  goodsLeft: 20000,
  shippingLeft: 0,
};

const AGREED = CaseCloseReason.AGREED;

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

const dispute = (over: Record<string, unknown> = {}) =>
  ({ id: "d-1", returnId: "r-1", status: "OPEN", ...over }) as never;

const disputes = (...list: never[]) =>
  vi
    .mocked(listOrderDisputes)
    .mockResolvedValue({ status: "ok", disputes: list });

const STORED =
  "Khiếu nại này đã được lưu. Hãy xử lý khiếu nại thay vì đóng khoản giữ.";
const UNCHECKED = "Chưa kiểm tra được khiếu nại. Hãy thử lại.";

describe("the close of a dispute hold", () => {
  beforeEach(() => {
    as("dispute.decide");
    disputes();
    vi.mocked(closeDisputeHold).mockResolvedValue({ status: "ok" });
  });

  it("asks for dispute.decide", async () => {
    as("return.view", "dispute.view", "return.decide", "refund.decide");
    expect(
      (await closeDisputeHoldAction("o-1", "r-1", AGREED, "gone")).ok,
    ).toBe(false);
    expect(await findDisputeOfHoldAction("o-1", "r-1")).toEqual({
      status: "unknown",
    });
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(
      closeDisputeHoldAction("o-1", "r-1", AGREED, "gone"),
    ).rejects.toThrow("NEXT_REDIRECT");
    await expect(findDisputeOfHoldAction("o-1", "r-1")).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(listOrderDisputes).not.toHaveBeenCalled();
    expect(closeDisputeHold).not.toHaveBeenCalled();
  });

  it("sends the trimmed note and reads the lists again", async () => {
    disputes(
      dispute({ status: "REJECTED" }),
      dispute({ id: "d-2", returnId: "r-2" }),
    );
    expect(await findDisputeOfHoldAction("o-1", "r-1")).toEqual({
      status: "none",
    });
    expect(
      await closeDisputeHoldAction("o-1", "r-1", AGREED, " gone "),
    ).toEqual({
      ok: true,
      data: { message: "Đã đóng khoản giữ." },
    });
    expect(listOrderDisputes).toHaveBeenCalledWith("o-1");
    expect(closeDisputeHold).toHaveBeenCalledWith("r-1", AGREED, "gone");
    for (const path of ["/admin/undos", "/admin/returns"]) {
      expect(revalidatePath).toHaveBeenCalledWith(path);
    }
  });

  it("closes no hold that has a dispute", async () => {
    for (const status of ["OPEN", "INVESTIGATING"]) {
      disputes(dispute({ status }));
      expect(await findDisputeOfHoldAction("o-1", "r-1")).toEqual({
        status: "open",
        disputeId: "d-1",
      });
      expect(
        await closeDisputeHoldAction("o-1", "r-1", AGREED, "gone"),
      ).toEqual({
        ok: false,
        error: STORED,
      });
    }
    vi.mocked(listOrderDisputes).mockResolvedValue({ status: "unavailable" });
    expect(await findDisputeOfHoldAction("o-1", "r-1")).toEqual({
      status: "unknown",
    });
    expect(await closeDisputeHoldAction("o-1", "r-1", AGREED, "gone")).toEqual({
      ok: false,
      error: UNCHECKED,
    });
    expect(closeDisputeHold).not.toHaveBeenCalled();
    expect(revalidatePath).toHaveBeenCalledWith("/admin/undos");
  });

  it.each([
    [
      "not_closable",
      "Chỉ đóng được khoản giữ chưa có khiếu nại sau 24 giờ. Hãy tải lại trang.",
    ],
    ["forbidden", "Bạn không có quyền thực hiện thao tác này."],
    ["not_found", "Không tìm thấy khoản giữ này."],
    [
      "unavailable",
      "Hệ thống đơn hàng hoặc nhật ký kiểm toán đang gián đoạn. Vui lòng thử lại sau.",
    ],
  ] as const)(
    "claims nothing when a hold is not closed: %s",
    async (status, error) => {
      vi.mocked(closeDisputeHold).mockResolvedValue({ status });
      expect(
        await closeDisputeHoldAction("o-1", "r-1", AGREED, "gone"),
      ).toEqual({
        ok: false,
        error,
      });
      expect(revalidatePath).toHaveBeenCalledWith("/admin/undos");
    },
  );

  it("sends no empty id and no bad note", async () => {
    for (const [order, ret, note] of [
      ["", "r-1", "gone"],
      ["o-1", "", "gone"],
      ["o-1", "r-1", "  "],
      ["o-1", "r-1", "x".repeat(501)],
    ]) {
      expect(
        (await closeDisputeHoldAction(order, ret, CaseCloseReason.OTHER, note))
          .ok,
      ).toBe(false);
    }
    for (const code of [CaseCloseReason.UNSPECIFIED, 99 as CaseCloseReason]) {
      expect((await closeDisputeHoldAction("o-1", "r-1", code, "x")).ok).toBe(
        false,
      );
    }
    expect(closeDisputeHold).not.toHaveBeenCalled();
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
      "Chỉ còn hoàn được 97.000đ tiền hàng và 32.000đ phí vận chuyển. Phần đang có yêu cầu (đơn tiền mặt: cả yêu cầu đã từ chối) không tính vào đây.",
    ],
    [
      { reason: "CANCEL_ORDER_INSTEAD", goodsLeft: 0, shippingLeft: 0 },
      "Đơn chưa gửi và khoản hoàn này không để lại gì để giao. Hãy hủy đơn, hoặc nhập số tiền nhỏ hơn.",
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
