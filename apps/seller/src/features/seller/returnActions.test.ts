import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { decideReturn, reportCashPaid } from "@/lib/gateway/orders";
import { quoteReturn, recordGoodsBack } from "@/lib/gateway/undos";
import {
  ReturnDecision,
  ReturnKind,
  ReturnRejectReason,
  ReturnStatus,
  UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";

import {
  approveReturnAction,
  quoteUndoAction,
  recordGoodsBackAction,
  refundReturnAction,
  rejectReturnAction,
  reportCashPaidAction,
} from "./actions";

vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  decideReturn: vi.fn(),
  reportCashPaid: vi.fn(),
}));
vi.mock("@/lib/gateway/undos", () => ({
  quoteReturn: vi.fn(),
  recordGoodsBack: vi.fn(),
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

  it("sends the reason of a rejection", async () => {
    vi.mocked(decideReturn).mockResolvedValue(view);
    const res = await rejectReturnAction(
      "r1",
      "o1",
      ReturnRejectReason.GOODS_USED,
    );
    expect(res.ok).toBe(true);
    expect(decideReturn).toHaveBeenCalledTimes(1);
    expect(decideReturn).toHaveBeenCalledWith(
      "r1",
      ReturnDecision.REJECT,
      ReturnRejectReason.GOODS_USED,
    );
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
  });

  it("does not send a rejection without a reason", async () => {
    const res = await rejectReturnAction(
      "r1",
      "o1",
      ReturnRejectReason.UNSPECIFIED,
    );
    expect(res.ok).toBe(false);
    expect(decideReturn).not.toHaveBeenCalled();
  });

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
      "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này. Hãy tải lại trang.",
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
      new ConnectError("return is not approved", Code.FailedPrecondition),
    );
    const res = await refundReturnAction("r1", "o1");
    expect(res).toEqual({ ok: false, error: GENERIC });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
  });

  it.each([
    [
      "RETURN_STATUS_NOT_ALLOWED",
      "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này. Hãy tải lại trang.",
    ],
    [
      "ORDER_STATUS_NOT_ALLOWED",
      "Trạng thái hiện tại của đơn hàng không cho phép thao tác này. Hãy tải lại trang.",
    ],
  ])("a return refused with %s shows its own text", async (reason, error) => {
    vi.mocked(decideReturn).mockRejectedValue(
      refusal(reason, Code.FailedPrecondition),
    );
    expect(await refundReturnAction("r1", "o1")).toEqual({ ok: false, error });
  });
});

describe("quote of a claim", () => {
  const ask = { orderId: "o1", returnId: "r1" };
  const quote = {
    asked: 10,
    money: 9,
    xu: 1,
    goods: 10,
    shipping: 0,
    channel: UndoChannel.PROVIDER,
    goodsLeft: 10,
    shippingLeft: 0,
    platformVoucher: 0,
  };

  it("answers the quote and changes nothing", async () => {
    vi.mocked(quoteReturn).mockResolvedValue(quote);
    expect(await quoteUndoAction(ask)).toEqual({ status: "ok", quote });
    expect(quoteReturn).toHaveBeenCalledWith("o1", "r1");
    expect(revalidatePath).not.toHaveBeenCalled();
  });

  it.each([Code.FailedPrecondition, Code.InvalidArgument])(
    "a refusal with a reason says its text: %s",
    async (code) => {
      vi.mocked(quoteReturn).mockRejectedValue(
        refusal("RETURN_STATUS_NOT_ALLOWED", code),
      );
      expect(await quoteUndoAction(ask)).toEqual({
        status: "refused",
        error:
          "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này. Hãy tải lại trang.",
      });
    },
  );

  it.each([
    new Error("boom"),
    new ConnectError("no reason", Code.FailedPrecondition),
    refusal("RETURN_STATUS_NOT_ALLOWED", Code.Unavailable),
  ])("any other failure is unavailable: %s", async (err) => {
    vi.mocked(quoteReturn).mockRejectedValue(err);
    expect(await quoteUndoAction(ask)).toEqual({ status: "unavailable" });
  });
});

describe("goods back", () => {
  const lines = [
    { orderItemId: "i1", quantity: 1 },
    { orderItemId: "i2", quantity: 0 },
  ];
  const NO_ANSWER = "Chưa nhận được kết quả. Vui lòng thử lại.";

  it("records the numbers, then reads the page again", async () => {
    vi.mocked(recordGoodsBack).mockResolvedValue();
    expect(await recordGoodsBackAction("r1", "o1", lines)).toEqual({
      ok: true,
    });
    expect(recordGoodsBack).toHaveBeenCalledWith("r1", lines);
    expect(decideReturn).not.toHaveBeenCalled();
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
  });

  it.each([
    [
      refusal("GOODS_BACK_RECORDED", Code.FailedPrecondition),
      "Bạn đã báo số lượng bán lại cho yêu cầu này. Muốn thay đổi, hãy sửa tồn kho của sản phẩm.",
    ],
    [
      new ConnectError("no", Code.PermissionDenied),
      "Bạn không có quyền thực hiện thao tác này.",
    ],
    [new ConnectError("down", Code.Unavailable), NO_ANSWER],
    [new ConnectError("late", Code.DeadlineExceeded), NO_ANSWER],
    [new ConnectError("?", Code.Unknown), NO_ANSWER],
    [new ConnectError("cut", Code.Aborted), NO_ANSWER],
    [new ConnectError("boom", Code.Internal), NO_ANSWER],
    [new ConnectError("gone", Code.Canceled), NO_ANSWER],
    [new Error("socket"), NO_ANSWER],
  ])("says what happened: %s", async (err, error) => {
    vi.mocked(recordGoodsBack).mockRejectedValue(err);
    expect(await recordGoodsBackAction("r1", "o1", lines)).toEqual({
      ok: false,
      error,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
  });
});

describe("a return action without an answer", () => {
  const NO_ANSWER = "Chưa nhận được kết quả. Vui lòng thử lại.";
  const failures = [
    new ConnectError("down", Code.Unavailable),
    new ConnectError("boom", Code.Internal),
    new Error("socket"),
  ];

  describe.each([
    ["approve", decideReturn, () => approveReturnAction("r1", "o1")],
    ["refund", decideReturn, () => refundReturnAction("r1", "o1")],
    [
      "reject",
      decideReturn,
      () => rejectReturnAction("r1", "o1", ReturnRejectReason.GOODS_USED),
    ],
    ["cash", reportCashPaid, () => reportCashPaidAction("r1", "o1")],
  ] as const)("%s", (_n, call, act) => {
    it.each(failures)("says that no result came: %s", async (err) => {
      vi.mocked(call).mockRejectedValue(err);
      expect(await act()).toEqual({ ok: false, error: NO_ANSWER });
      expect(revalidatePath).toHaveBeenCalledWith("/seller/orders/o1");
    });
  });

  it("reads a known reason first", async () => {
    vi.mocked(decideReturn).mockRejectedValue(
      refusal("RETURN_STATUS_NOT_ALLOWED", Code.Unavailable),
    );
    expect(await refundReturnAction("r1", "o1")).toEqual({
      ok: false,
      error:
        "Yêu cầu đã đổi trạng thái, không thể thực hiện thao tác này. Hãy tải lại trang.",
    });
  });
});
