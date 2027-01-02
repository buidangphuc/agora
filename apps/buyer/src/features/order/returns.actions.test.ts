import { Code, ConnectError } from "@connectrpc/connect";
import { ErrorInfo } from "@fe-platform/contract/errors";
import { reasonText } from "@fe-platform/contract/views/refusals";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { confirmCashReceived, createReturnRequest } from "@/lib/gateway/undos";

import {
  confirmCashReceivedAction,
  createReturnRequestAction,
} from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/undos", () => ({
  createReturnRequest: vi.fn(),
  confirmCashReceived: vi.fn(),
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

const refusal = (
  reason: string,
  code: Code,
  domain = "order",
  metadata: Record<string, string> = {},
) =>
  new ConnectError("reworded server text", code, undefined, [
    new ErrorInfo({ reason, domain, metadata }),
  ]);

beforeEach(() => vi.clearAllMocks());

const CLAIM = {
  kind: "REFUND_ONLY" as const,
  reason: "DEFECTIVE" as const,
  amount: 1000,
};

const request = (orderId = "o1", note = "hỏng") =>
  createReturnRequestAction(orderId, CLAIM, note, "key-1");

describe("createReturnRequestAction", () => {
  it("creates the return request and returns its view", async () => {
    vi.mocked(createReturnRequest).mockResolvedValue({ repeated: false });
    const res = await request("o1", " hỏng ");
    expect(createReturnRequest).toHaveBeenCalledWith(
      "o1",
      CLAIM,
      "hỏng",
      "key-1",
    );
    expect(res).toEqual({ ok: true, repeated: false });
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
    vi.mocked(createReturnRequest).mockResolvedValue({ repeated: true });
    expect(await request()).toEqual({ ok: true, repeated: true });
  });

  it.each([
    ["unavailable", new ConnectError("x", Code.Unavailable)],
    ["a timeout", new ConnectError("x", Code.DeadlineExceeded)],
    ["unknown", new ConnectError("x", Code.Unknown)],
    ["a cut connection", new ConnectError("x", Code.Aborted)],
    ["an internal error", new ConnectError("x", Code.Internal)],
    ["a cancelled call", new ConnectError("x", Code.Canceled)],
    ["a thrown error", new Error("boom")],
  ])("does not know the result after %s", async (_, error) => {
    vi.mocked(createReturnRequest).mockRejectedValue(error);
    expect(await request()).toEqual({
      ok: false,
      error: GENERIC,
      unknown: true,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });
});

describe("createReturnRequestAction refusals", () => {
  it("Order lifecycle: a window-closed refusal is explained - window closed refusal is explained", async () => {
    vi.mocked(createReturnRequest).mockRejectedValue(
      refusal("RETURN_WINDOW_CLOSED", Code.FailedPrecondition, "order", {
        window_seconds: "1296000",
      }),
    );
    const res = await request();
    expect(res).toEqual({
      ok: false,
      error: reasonText("order/RETURN_WINDOW_CLOSED", "buyer", {
        window_seconds: "1296000",
      }),
    });
  });

  it("Order lifecycle: a window-closed refusal is explained - other refusals have their own text or the generic one", async () => {
    vi.mocked(createReturnRequest).mockRejectedValue(
      new ConnectError("order not eligible", Code.FailedPrecondition),
    );
    expect(await request()).toEqual({
      ok: false,
      error: GENERIC,
    });
    for (const [reason, code, error] of [
      [
        "ORDER_NOT_DELIVERED",
        Code.FailedPrecondition,
        reasonText("order/ORDER_NOT_DELIVERED", "buyer"),
      ],
      [
        "ORDER_NOT_RETURNABLE",
        Code.FailedPrecondition,
        "Đơn hàng ở trạng thái hiện tại không thể trả hàng.",
      ],
      [
        "NOTHING_TO_RETURN",
        Code.FailedPrecondition,
        "Với lựa chọn này không còn số tiền nào có thể hoàn.",
      ],
      [
        "CLAIMED_WITHOUT_GOODS",
        Code.FailedPrecondition,
        "Đơn này đã có yêu cầu hoàn tiền không trả hàng, nên bạn không thể gửi thêm yêu cầu trả hàng.",
      ],
      [
        "RETURN_UNITS_TAKEN",
        Code.FailedPrecondition,
        "Một số sản phẩm đã nằm trong yêu cầu khác hoặc đã được trả. Hãy kiểm tra lại số lượng.",
      ],
      [
        "REQUEST_KEY_TAKEN",
        Code.FailedPrecondition,
        "Yêu cầu này đã được gửi với nội dung khác. Hãy tải lại trang để xem.",
      ],
      [
        "REFUND_AMOUNT_INVALID",
        Code.InvalidArgument,
        "Số tiền hoàn không hợp lệ hoặc vượt quá số tiền còn có thể hoàn.",
      ],
    ] as const) {
      vi.mocked(createReturnRequest).mockRejectedValue(refusal(reason, code));
      expect(await request()).toEqual({
        ok: false,
        error,
      });
    }
  });

  it("Order lifecycle: a return on an order that is not the buyer's is refused - foreign order return is refused", async () => {
    vi.mocked(createReturnRequest).mockRejectedValue(
      new ConnectError("order not found", Code.PermissionDenied),
    );
    const res = await request("o2");
    expect(res.ok).toBe(false);
    if (!res.ok) expect(res.error).toBe(GENERIC);
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o2");
  });
});

describe("confirmCashReceivedAction", () => {
  it("confirms the cash and revalidates the order", async () => {
    vi.mocked(confirmCashReceived).mockResolvedValue();
    const res = await confirmCashReceivedAction("o1", "r1");
    expect(confirmCashReceived).toHaveBeenCalledWith("r1");
    expect(res.ok).toBe(true);
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });

  it.each([
    [
      "RETURN_STATUS_NOT_ALLOWED",
      Code.FailedPrecondition,
      "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này. Hãy tải lại trang.",
    ],
    ["", Code.PermissionDenied, "Bạn không có quyền thực hiện thao tác này."],
  ])("maps a refused cash confirmation: %s %s", async (reason, code, error) => {
    vi.mocked(confirmCashReceived).mockRejectedValue(refusal(reason, code));
    expect(await confirmCashReceivedAction("o1", "r1")).toEqual({
      ok: false,
      error,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });
});
