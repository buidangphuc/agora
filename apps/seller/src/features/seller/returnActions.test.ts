import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { updateReturnStatus } from "@/lib/gateway/orders";
import { ReturnStatus } from "@fe-platform/contract/platform/order/v1/order_pb";

import {
  approveReturnAction,
  refundReturnAction,
  rejectReturnAction,
  settleReturnOutsideAction,
} from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({ updateReturnStatus: vi.fn() }));
// A payment refund call must never be reachable from these actions.
vi.mock("@/lib/gateway/payment", () => ({ requestPayout: vi.fn() }));
vi.mock("@/lib/gateway/listings", () => ({}));
vi.mock("@/lib/gateway/promotion", () => ({}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));

const view = {
  id: "r1",
  orderId: "o1",
  reason: "x",
  refundAmount: 1,
  status: ReturnStatus.REFUNDED,
  statusText: "Đã hoàn tiền",
  canEscalate: false,
  autoRefundAt: "",
  cashPart: 0,
  xuPart: 0,
  voucherPart: 0,
  valuedAt: "",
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
    ["approve", approveReturnAction, ReturnStatus.APPROVED],
    ["reject", rejectReturnAction, ReturnStatus.REJECTED],
    ["refund", refundReturnAction, ReturnStatus.REFUNDED],
    ["settle", settleReturnOutsideAction, ReturnStatus.SETTLED_OUTSIDE],
  ] as const)(
    "%s calls updateReturnStatus only, then revalidates",
    async (_n, action, status) => {
      vi.mocked(updateReturnStatus).mockResolvedValue(view);
      const res = await action("r1", "o1");
      expect(updateReturnStatus).toHaveBeenCalledWith("r1", status);
      expect(res.ok).toBe(true);
      expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
    },
  );

  it("returns the gateway error and still revalidates, so the page shows the real status", async () => {
    vi.mocked(updateReturnStatus).mockRejectedValue(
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
      "ORDER_NOT_PAID_ONLINE",
      "Đơn thanh toán khi nhận hàng (COD): việc hoàn tiền được xử lý ngoài hệ thống.",
    ],
  ])("a return refused with %s shows its own text", async (reason, error) => {
    vi.mocked(updateReturnStatus).mockRejectedValue(
      refusal(reason, Code.FailedPrecondition),
    );
    expect(await refundReturnAction("r1", "o1")).toEqual({ ok: false, error });
  });
});
