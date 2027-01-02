import {
  CaseCloseReason,
  GoodwillReason,
  ReturnRejectReason,
  UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { RefundByHandReason } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { ProviderRefundRow } from "@/lib/gateway/providerRefunds";
import { ToastProvider } from "@fe-platform/ui/adapters/ToastProvider";

const actions = vi.hoisted(() => ({
  closeCashClaimAction: vi.fn(),
  decideReturnAction: vi.fn(),
  forceCancelAction: vi.fn(),
  handOverOrderAction: vi.fn(),
  closeDisputeHoldAction: vi.fn(),
  findDisputeOfHoldAction: vi.fn(),
  quoteUndoAction: vi.fn(),
  retryUndoBookingAction: vi.fn(),
  createGoodwillRefundAction: vi.fn(),
  refundPaidByHandAction: vi.fn(),
  retryRefundAction: vi.fn(),
}));
const router = vi.hoisted(() => ({ refresh: vi.fn(), push: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router }));
vi.mock("@/features/orders/actions", () => actions);
vi.mock("@/features/undos/actions", () => actions);
vi.mock("@/features/finance/goodwillActions", () => actions);
vi.mock("@/features/admin/refundActions", () => actions);

import { RefundRowControls } from "@/features/admin/RefundRowControls";
import { GoodwillRefundForm } from "@/features/finance/GoodwillRefundForm";
import { CloseCashControl } from "@/features/orders/CloseCashControl";
import { ApproveControl } from "@/features/undos/ApproveControl";
import { CloseHoldControl } from "@/features/undos/CloseHoldControl";
import { RefundNowControl } from "@/features/undos/RefundNowControl";
import { RejectReturnControl } from "@/features/undos/RejectReturnControl";

const quote = {
  asked: 130000,
  money: 130000,
  xu: 0,
  goods: 100000,
  shipping: 30000,
  platformVoucher: 5000,
  goodsLeft: 500000,
  shippingLeft: 30000,
  channel: UndoChannel.SELLER_CASH,
  cash: true,
};

beforeEach(() => {
  for (const mock of Object.values(actions)) mock.mockReset();
  actions.quoteUndoAction.mockResolvedValue({ status: "ok", quote });
  actions.findDisputeOfHoldAction.mockResolvedValue({ status: "none" });
});
afterEach(cleanup);

const draw = (node: React.ReactNode) =>
  render(<ToastProvider>{node}</ToastProvider>);
const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));
const dialog = () => screen.getByRole("dialog");
const button = (name: string) => within(dialog()).getByRole("button", { name });
const choose = (value: number) =>
  fireEvent.change(within(dialog()).getByRole("combobox"), {
    target: { value: String(value) },
  });
const write = (text: string) =>
  fireEvent.change(within(dialog()).getByLabelText(/^Ghi chú/), {
    target: { value: text },
  });

describe("closing a cash claim", () => {
  it("sends a reason code and wants a note only for other", async () => {
    actions.closeCashClaimAction.mockResolvedValue({
      ok: false,
      error: "Từ chối.",
    });
    draw(<CloseCashControl returnId="r-1" />);
    press("Đóng khoản tiền mặt");
    expect(button("Xác nhận")).toBeDisabled();
    choose(CaseCloseReason.OTHER);
    expect(button("Xác nhận")).toBeDisabled();
    choose(CaseCloseReason.AGREED);
    fireEvent.click(button("Xác nhận"));

    expect(await within(dialog()).findByText("Từ chối.")).toBeInTheDocument();
    expect(actions.closeCashClaimAction).toHaveBeenCalledWith(
      "r-1",
      CaseCloseReason.AGREED,
      "",
    );
  });
});

describe("closing a dispute hold", () => {
  it("sends a reason code with the note", async () => {
    actions.closeDisputeHoldAction.mockResolvedValue({
      ok: true,
      data: { message: "Đã đóng khoản giữ." },
    });
    draw(<CloseHoldControl orderId="o-1" returnId="r-1" label="Đóng giữ" />);
    press("Đóng giữ");
    await within(dialog()).findByRole("combobox");
    choose(CaseCloseReason.OTHER);
    write("Khách gọi");
    fireEvent.click(button("Xác nhận"));

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(actions.closeDisputeHoldAction).toHaveBeenCalledWith(
      "o-1",
      "r-1",
      CaseCloseReason.OTHER,
      "Khách gọi",
    );
  });
});

describe("deciding a return", () => {
  it("does not approve without its figure", async () => {
    actions.quoteUndoAction.mockResolvedValue({ status: "unavailable" });
    draw(<ApproveControl orderId="o-1" returnId="r-1" label="Duyệt" />);
    press("Duyệt");
    await within(dialog()).findByRole("button", { name: "Thử lại" });
    expect(button("Xác nhận duyệt")).toBeDisabled();
  });

  it.each([
    [
      "Hoàn ngay",
      "Xác nhận hoàn tiền",
      <RefundNowControl
        key="refund"
        orderId="o-1"
        returnId="r-1"
        label="Hoàn ngay"
      />,
      "refund",
    ],
    [
      "Duyệt",
      "Xác nhận duyệt",
      <ApproveControl
        key="approve"
        orderId="o-1"
        returnId="r-1"
        label="Duyệt"
      />,
      "approve",
    ],
  ])("shows what is refunded before %s", async (open, confirm, node, sent) => {
    actions.decideReturnAction.mockResolvedValue({
      ok: false,
      error: "Không được.",
    });
    draw(node);
    press(open);
    expect(
      await within(dialog()).findByText("Phí vận chuyển"),
    ).toBeInTheDocument();
    expect(
      within(dialog()).getByText("Voucher sàn thu lại"),
    ).toBeInTheDocument();
    fireEvent.click(button(confirm));

    expect(
      await within(dialog()).findByText("Không được."),
    ).toBeInTheDocument();
    expect(actions.decideReturnAction).toHaveBeenCalledWith("r-1", sent);
  });

  it("rejects only with a chosen reason", async () => {
    actions.decideReturnAction.mockResolvedValue({
      ok: true,
      data: { message: "Đã từ chối yêu cầu." },
    });
    draw(<RejectReturnControl returnId="r-1" label="Từ chối" />);
    press("Từ chối");
    expect(button("Xác nhận từ chối")).toBeDisabled();
    choose(ReturnRejectReason.GOODS_USED);
    fireEvent.click(button("Xác nhận từ chối"));

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });
});

describe("a goodwill refund", () => {
  it("shows the quote and sends a reason code", async () => {
    actions.createGoodwillRefundAction.mockResolvedValue({
      ok: false,
      error: "Không được.",
    });
    draw(<GoodwillRefundForm orderId="o-1" />);
    press("Hoàn tiền");
    fireEvent.change(screen.getByLabelText("Tiền hàng (đồng)"), {
      target: { value: "100000" },
    });
    fireEvent.click(screen.getByLabelText("Người bán"));
    choose(GoodwillReason.LATE_DELIVERY);
    await waitFor(() => expect(button("Hoàn tiền")).not.toBeDisabled());
    fireEvent.click(button("Hoàn tiền"));

    expect(
      await within(dialog()).findByText("Voucher sàn thu lại"),
    ).toBeInTheDocument();
    fireEvent.click(button("Xác nhận hoàn tiền"));
    expect(
      await within(dialog()).findByText("Không được."),
    ).toBeInTheDocument();
    expect(actions.createGoodwillRefundAction).toHaveBeenCalledWith(
      "o-1",
      expect.any(String),
      100000,
      0,
      GoodwillReason.LATE_DELIVERY,
      "",
      "seller",
    );
  });
});

describe("a refund at the payment provider", () => {
  const refund = { id: "f-1", amount: 50000 } as ProviderRefundRow;

  it("asks before it sends the refund again", async () => {
    actions.retryRefundAction.mockResolvedValue({
      ok: true,
      message: "Đã đưa vào hàng đợi.",
    });
    draw(<RefundRowControls refund={refund} />);
    press("Gửi lại");
    expect(actions.retryRefundAction).not.toHaveBeenCalled();
    fireEvent.click(button("Xác nhận gửi lại"));
    await waitFor(() =>
      expect(actions.retryRefundAction).toHaveBeenCalledWith("f-1"),
    );
  });

  it("keeps the dialog on a refund settled elsewhere and reads the list on close", async () => {
    router.refresh.mockReset();
    actions.retryRefundAction.mockResolvedValue({
      ok: false,
      handled: true,
      error: "Đã được xử lý.",
    });
    draw(<RefundRowControls refund={refund} />);
    press("Gửi lại");
    fireEvent.click(button("Xác nhận gửi lại"));
    expect(
      await within(dialog()).findByText("Đã được xử lý."),
    ).toBeInTheDocument();
    expect(router.refresh).not.toHaveBeenCalled();
    fireEvent.click(button("Hủy"));
    expect(router.refresh).toHaveBeenCalledTimes(1);
  });

  it("records a payment by hand with a reason code", async () => {
    actions.refundPaidByHandAction.mockResolvedValue({
      ok: false,
      error: "Mã đã dùng.",
    });
    draw(<RefundRowControls refund={refund} />);
    press("Đã trả thủ công");
    expect(button("Xác nhận đã trả tiền")).toBeDisabled();
    fireEvent.change(
      within(dialog()).getByLabelText(/Mã giao dịch ngân hàng/),
      { target: { value: "FT123" } },
    );
    choose(RefundByHandReason.ACCOUNT_CLOSED);
    fireEvent.click(button("Xác nhận đã trả tiền"));

    expect(
      await within(dialog()).findByText("Mã đã dùng."),
    ).toBeInTheDocument();
    expect(actions.refundPaidByHandAction).toHaveBeenCalledWith(
      "f-1",
      RefundByHandReason.ACCOUNT_CLOSED,
      "",
      "FT123",
    );
  });
});
