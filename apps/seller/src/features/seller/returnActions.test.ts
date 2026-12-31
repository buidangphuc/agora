import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { decideReturn, reportCashPaid } from "@/lib/gateway/orders";
import {
  ReturnDecision,
  ReturnKind,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import {
  approveReturnAction,
  refundReturnAction,
  rejectReturnAction,
  reportCashPaidAction,
} from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  decideReturn: vi.fn(),
  reportCashPaid: vi.fn(),
}));
// A payment refund call must never be reachable from these actions.
vi.mock("@/lib/gateway/payment", () => ({ requestPayout: vi.fn() }));
vi.mock("@/lib/gateway/listings", () => ({}));
vi.mock("@/lib/gateway/promotion", () => ({}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));

const view = {
  id: "r1",
  orderId: "o1",
  reason: "x",
  kind: ReturnKind.GOODS as const,
  refundAmount: 1,
  status: ReturnStatus.REFUND_DECIDED,
  statusText: "Đã chấp nhận hoàn tiền",
  canEscalate: false,
  autoRefundAt: "",
  cashPart: 0,
  xuPart: 0,
  voucherPart: 0,
  valuedAt: "",
  moneyState: UndoMoneyState.UNSPECIFIED,
};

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

describe("seller return actions", () => {
  it.each([
    ["approve", approveReturnAction, ReturnDecision.APPROVE],
    ["reject", rejectReturnAction, ReturnDecision.REJECT],
    ["refund", refundReturnAction, ReturnDecision.REFUND_NOW],
  ] as const)(
    "%s calls decideReturn only, then revalidates",
    async (_n, action, decision) => {
      vi.mocked(decideReturn).mockResolvedValue(view);
      const res = await action("r1", "o1");
      expect(decideReturn).toHaveBeenCalledWith("r1", decision);
      expect(reportCashPaid).not.toHaveBeenCalled();
      expect(res.ok).toBe(true);
      expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
    },
  );

  it("reports the cash through its own call, then revalidates", async () => {
    vi.mocked(reportCashPaid).mockResolvedValue(view);
    const res = await reportCashPaidAction("r1", "o1");
    expect(reportCashPaid).toHaveBeenCalledWith("r1");
    expect(decideReturn).not.toHaveBeenCalled();
    expect(res.ok).toBe(true);
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
  });

  it.each([
    [
      "RETURN_STATUS_NOT_ALLOWED",
      Code.FailedPrecondition,
      "Yêu cầu trả hàng đã đổi trạng thái, không thể thực hiện thao tác này.",
    ],
    ["", Code.PermissionDenied, "Bạn không có quyền thực hiện thao tác này."],
  ])("maps a refused cash report: %s %s", async (reason, code, error) => {
    vi.mocked(reportCashPaid).mockRejectedValue(refusal(reason, code));
    expect(await reportCashPaidAction("r1", "o1")).toEqual({
      ok: false,
      error,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
  });

  it("returns the gateway error and still revalidates, so the page shows the real status", async () => {
    vi.mocked(decideReturn).mockRejectedValue(
      new Error("return is not approved"),
    );
    const res = await refundReturnAction("r1", "o1");
    expect(res).toEqual({ ok: false, error: GENERIC });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
  });

  it.each([
    [
      "RETURN_STATUS_NOT_ALLOWED",
      "Yêu cầu trả hàng đã đổi trạng thái, không thể thực hiện thao tác này.",
    ],
    [
      "ORDER_STATUS_NOT_ALLOWED",
      "Trạng thái hiện tại của đơn hàng không cho phép thao tác này.",
    ],
  ])("a return refused with %s shows its own text", async (reason, error) => {
    vi.mocked(decideReturn).mockRejectedValue(
      refusal(reason, Code.FailedPrecondition),
    );
    expect(await refundReturnAction("r1", "o1")).toEqual({ ok: false, error });
  });
});
