import { setupUser } from "@/test/user";
import {
  CancelReason,
  ReturnKind,
  ReturnReason,
  ReturnRejectReason,
  UndoAction,
  UndoActor,
  UndoBearer,
  UndoChannel,
  UndoKind,
  UndoStage,
  UndoStockState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentMethod,
  UndoBookingState,
  UndoRefusal,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import type { ViewUndo } from "@fe-platform/contract/views/undos";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, waitFor } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { SellerReturns } from "./SellerReturns";
import { recordGoodsBackAction } from "./actions";

vi.mock("./actions", () => ({
  approveReturnAction: vi.fn(),
  rejectReturnAction: vi.fn(),
  refundReturnAction: vi.fn(),
  reportCashPaidAction: vi.fn(),
  quoteUndoAction: vi.fn(),
  recordGoodsBackAction: vi.fn(),
}));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const decided: ViewUndo = {
  key: "u1",
  undoId: "u1",
  returnId: "r1",
  orderId: "o1",
  kind: UndoKind.RETURN,
  stage: UndoStage.UNDO_DONE,
  channel: UndoChannel.PROVIDER,
  borneBy: UndoBearer.SELLER,
  actor: UndoActor.UNSPECIFIED,
  openedAt: "2026-12-20T03:00:00.000Z",
  stageAt: "2026-12-20T03:00:00.000Z",
  deadlineAt: "",
  asked: 300000,
  money: 300000,
  xu: 0,
  estimated: false,
  partsUnknown: false,
  xuReturned: false,
  paidByHand: false,
  cancelReason: CancelReason.UNSPECIFIED,
  returnReason: ReturnReason.DEFECTIVE,
  rejectReason: ReturnRejectReason.UNSPECIFIED,
  returnNote: "",
  staffNote: "",
  platformVoucher: 0,
  sellerNet: 0,
  bookingState: UndoBookingState.UNSPECIFIED,
  refusal: UndoRefusal.UNSPECIFIED,
  actions: [UndoAction.RECORD_GOODS_BACK],
  cashReported: false,
  awarded: 0,
  disputeId: "",
  disputeOpenedAt: "",
  disputeUnconfirmed: false,
  orderMoneyHeld: false,
  returnKind: ReturnKind.GOODS,
  lines: [
    {
      orderItemId: "i1",
      title: "Áo thun",
      variantName: "Đỏ",
      quantity: 2,
      goodsValue: 200000,
      restock: null,
    },
    {
      orderItemId: "i2",
      title: "Áo thun",
      variantName: "Xanh",
      quantity: 1,
      goodsValue: 100000,
      restock: null,
    },
  ],
  stockState: UndoStockState.WAITING_SELLER,
  shipping: 0,
};

const returns = (undo: ViewUndo) => (
  <SellerReturns
    orderId="o1"
    method={PaymentMethod.MOCK_MOMO}
    list={{
      status: "ok",
      undos: [undo],
      canRequestReturn: false,
      canCancel: false,
    }}
  />
);

const red = () =>
  screen.getByRole("spinbutton", { name: "Số lượng Áo thun (Đỏ)" });
const blue = () =>
  screen.getByRole("spinbutton", { name: "Số lượng Áo thun (Xanh)" });
const submit = () => screen.getByTestId("goods-back-submit");

async function open() {
  const user = setupUser();
  const view = render(returns(decided));
  await user.click(screen.getByTestId("undo-action-goods-back"));
  return { user, view };
}

beforeEach(() => vi.clearAllMocks());

describe("GoodsBackDialog", () => {
  it("asks for every line and sends once", async () => {
    let answer!: (v: { ok: true }) => void;
    vi.mocked(recordGoodsBackAction).mockReturnValue(
      new Promise((r) => {
        answer = r;
      }),
    );
    const { user, view } = await open();
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent("Bao nhiêu sản phẩm bán lại được?");
    expect(dialog).toHaveTextContent(
      "Sản phẩm bán lại được sẽ được cộng vào kho nếu bạn còn bán sản phẩm đó. Bạn chỉ báo được một lần cho mỗi yêu cầu.",
    );
    expect(red()).toHaveValue("");
    expect(blue()).toHaveValue("");
    expect(submit()).toBeDisabled();
    expect(await violations(dialog)).toEqual([]);
    await user.type(red(), "1");
    expect(submit()).toBeDisabled();
    await user.type(blue(), "0");
    await user.dblClick(submit());
    expect(recordGoodsBackAction).toHaveBeenCalledTimes(1);
    expect(recordGoodsBackAction).toHaveBeenCalledWith("r1", "o1", [
      { orderItemId: "i1", quantity: 1 },
      { orderItemId: "i2", quantity: 0 },
    ]);
    answer({ ok: true });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(toast.success).toHaveBeenCalledWith("Đã ghi nhận số lượng bán lại.");
    view.rerender(
      returns({
        ...decided,
        actions: [],
        stockState: UndoStockState.OWED,
        lines: decided.lines.map((l, i) => ({ ...l, restock: i ? 0 : 1 })),
      }),
    );
    expect(
      screen.getByText("1 sản phẩm đang được đưa lại vào kho."),
    ).toBeInTheDocument();
  });

  it("sends nothing for sale and shows a refusal", async () => {
    const refused =
      "Bạn đã báo số lượng bán lại cho yêu cầu này. Muốn thay đổi, hãy sửa tồn kho của sản phẩm.";
    vi.mocked(recordGoodsBackAction)
      .mockResolvedValueOnce({ ok: true })
      .mockResolvedValueOnce({ ok: false, error: refused });
    const { user } = await open();
    await user.click(screen.getByTestId("goods-back-none"));
    expect(red()).toHaveValue("0");
    expect(blue()).toHaveValue("0");
    await user.click(submit());
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(recordGoodsBackAction).toHaveBeenLastCalledWith("r1", "o1", [
      { orderItemId: "i1", quantity: 0 },
      { orderItemId: "i2", quantity: 0 },
    ]);

    await user.click(screen.getByTestId("undo-action-goods-back"));
    expect(red()).toHaveValue("");
    await user.click(screen.getByTestId("goods-back-none"));
    await user.click(submit());
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(refused),
    );
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("sends nothing while a number is deleted", async () => {
    const { user } = await open();
    await user.type(red(), "2");
    await user.type(blue(), "1");
    await user.clear(red());
    expect(submit()).toBeDisabled();
    await user.click(submit());
    expect(red()).toHaveValue("");
    expect(blue()).toHaveValue("1");
    expect(recordGoodsBackAction).not.toHaveBeenCalled();
  });

  it("keeps its numbers when the list cannot be read after no answer", async () => {
    vi.mocked(recordGoodsBackAction).mockRejectedValue(new Error("offline"));
    const { user, view } = await open();
    await user.type(red(), "2");
    await user.type(blue(), "1");
    await user.click(submit());
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Chưa nhận được kết quả. Vui lòng thử lại.",
      ),
    );
    view.rerender(
      <SellerReturns
        orderId="o1"
        method={PaymentMethod.MOCK_MOMO}
        list={{ status: "unavailable" }}
      />,
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(red()).toHaveValue("2");
    expect(blue()).toHaveValue("1");
    expect(submit()).toBeEnabled();
  });

  it("keeps its numbers when no answer came", async () => {
    vi.mocked(recordGoodsBackAction).mockRejectedValue(new Error("offline"));
    const { user } = await open();
    await user.type(red(), "2");
    await user.type(blue(), "1");
    await user.click(submit());
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Chưa nhận được kết quả. Vui lòng thử lại.",
      ),
    );
    expect(red()).toHaveValue("2");
    expect(blue()).toHaveValue("1");
    expect(submit()).toBeEnabled();
  });
});
