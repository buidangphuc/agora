import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { confirmCashReceived, createReturnRequest } from "@/lib/gateway/orders";
import {
  ReturnKind,
  ReturnReason,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import {
  confirmCashReceivedAction,
  createReturnRequestAction,
} from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  createReturnRequest: vi.fn(),
  confirmCashReceived: vi.fn(),
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
]);

const refusal = (reason: string, code: Code, domain = "order") =>
  new ConnectError("reworded server text", code, undefined, [
    new ErrorInfo({ reason, domain }),
  ]);

beforeEach(() => vi.clearAllMocks());

describe("createReturnRequestAction", () => {
  it("rejects an empty reason without calling the gateway", async () => {
    const res = await createReturnRequestAction(
      "o1",
      "  ",
      1000,
      ReturnReason.DEFECTIVE,
    );
    expect(res.ok).toBe(false);
    expect(createReturnRequest).not.toHaveBeenCalled();
  });

  it("rejects a non-positive amount", async () => {
    const res = await createReturnRequestAction(
      "o1",
      "hỏng",
      0,
      ReturnReason.DEFECTIVE,
    );
    expect(res.ok).toBe(false);
    expect(createReturnRequest).not.toHaveBeenCalled();
  });

  it("creates the return request and returns its view", async () => {
    vi.mocked(createReturnRequest).mockResolvedValue({
      id: "r1",
      orderId: "o1",
      reason: "hỏng",
      kind: ReturnKind.GOODS as const,
      refundAmount: 1000,
      status: ReturnStatus.PENDING,
      statusText: "Chờ duyệt",
      canEscalate: false,
      autoRefundAt: "",
      cashPart: 0,
      xuPart: 0,
      voucherPart: 0,
      valuedAt: "",
      moneyState: UndoMoneyState.UNSPECIFIED,
    });
    const res = await createReturnRequestAction(
      "o1",
      " hỏng ",
      1000,
      ReturnReason.DEFECTIVE,
    );
    expect(createReturnRequest).toHaveBeenCalledWith(
      "o1",
      "hỏng",
      1000,
      ReturnReason.DEFECTIVE,
    );
    expect(res.ok).toBe(true);
    expect(res.ok && res.data?.id).toBe("r1");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });

  it("returns an error shape when the gateway throws", async () => {
    vi.mocked(createReturnRequest).mockRejectedValue(new Error("boom"));
    const res = await createReturnRequestAction(
      "o1",
      "hỏng",
      1000,
      ReturnReason.DEFECTIVE,
    );
    expect(res).toEqual({ ok: false, error: GENERIC });
  });
});

describe("createReturnRequestAction refusals", () => {
  it("Order lifecycle: a window-closed refusal is explained - window closed refusal is explained", async () => {
    vi.mocked(createReturnRequest).mockRejectedValue(
      refusal("RETURN_WINDOW_CLOSED", Code.FailedPrecondition),
    );
    const res = await createReturnRequestAction(
      "o1",
      "hỏng",
      1000,
      ReturnReason.DEFECTIVE,
    );
    expect(res).toEqual({
      ok: false,
      error: "Đã hết thời hạn trả hàng (15 ngày kể từ khi đơn hoàn thành).",
    });
  });

  it("Order lifecycle: a window-closed refusal is explained - other refusals have their own text or the generic one", async () => {
    vi.mocked(createReturnRequest).mockRejectedValue(
      new ConnectError("order not eligible", Code.FailedPrecondition),
    );
    expect(
      await createReturnRequestAction(
        "o1",
        "hỏng",
        1000,
        ReturnReason.DEFECTIVE,
      ),
    ).toEqual({
      ok: false,
      error: GENERIC,
    });
    for (const [reason, code, error] of [
      [
        "ORDER_NOT_RETURNABLE",
        Code.FailedPrecondition,
        "Đơn hàng ở trạng thái hiện tại không thể trả hàng.",
      ],
      [
        "NOTHING_TO_RETURN",
        Code.FailedPrecondition,
        "Đơn hàng không còn số tiền nào có thể hoàn.",
      ],
      [
        "REFUND_AMOUNT_INVALID",
        Code.InvalidArgument,
        "Số tiền hoàn không hợp lệ hoặc vượt quá số tiền còn có thể hoàn.",
      ],
    ] as const) {
      vi.mocked(createReturnRequest).mockRejectedValue(refusal(reason, code));
      expect(
        await createReturnRequestAction(
          "o1",
          "hỏng",
          1000,
          ReturnReason.DEFECTIVE,
        ),
      ).toEqual({
        ok: false,
        error,
      });
    }
  });

  it("Order lifecycle: a return on an order that is not the buyer's is refused - foreign order return is refused", async () => {
    vi.mocked(createReturnRequest).mockRejectedValue(
      new ConnectError("order not found", Code.PermissionDenied),
    );
    const res = await createReturnRequestAction(
      "o2",
      "hỏng",
      1000,
      ReturnReason.DEFECTIVE,
    );
    expect(res.ok).toBe(false);
    if (!res.ok) expect(res.error).toBe(GENERIC);
    expect(revalidatePath).not.toHaveBeenCalled();
  });
});

describe("confirmCashReceivedAction", () => {
  it("confirms the cash and revalidates the order", async () => {
    vi.mocked(confirmCashReceived).mockResolvedValue({ id: "r1" } as never);
    const res = await confirmCashReceivedAction("o1", "r1");
    expect(confirmCashReceived).toHaveBeenCalledWith("r1");
    expect(res.ok && res.data?.id).toBe("r1");
    expect(revalidatePath).toHaveBeenCalledWith("/account/orders/o1");
  });

  it.each([
    [
      "RETURN_STATUS_NOT_ALLOWED",
      Code.FailedPrecondition,
      "Yêu cầu trả hàng đã đổi trạng thái, không thể thực hiện thao tác này.",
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
