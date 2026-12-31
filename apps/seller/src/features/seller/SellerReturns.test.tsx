import type { ViewOrderReturn } from "@/lib/gateway/orders";
import type { ViewPaymentTransaction } from "@/lib/gateway/payment";
import { setupUser } from "@/test/user";
import {
  ReturnKind,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentRefundSource,
  PaymentStatus,
  ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, waitFor, within } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { SellerReturns } from "./SellerReturns";
import {
  approveReturnAction,
  refundReturnAction,
  rejectReturnAction,
  reportCashPaidAction,
} from "./actions";

const DECIDED = "Đã chấp nhận hoàn tiền";
const PAID = "Đã trả";

vi.mock("./actions", () => ({
  approveReturnAction: vi.fn(),
  rejectReturnAction: vi.fn(),
  refundReturnAction: vi.fn(),
  reportCashPaidAction: vi.fn(),
}));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const TEXT: Record<number, string> = {
  [ReturnStatus.PENDING]: "Chờ duyệt",
  [ReturnStatus.APPROVED]: "Đã duyệt",
  [ReturnStatus.REJECTED]: "Đã từ chối",
  [ReturnStatus.REFUND_DECIDED]: DECIDED,
};

function ret(status: ReturnStatus, over: Partial<ViewOrderReturn> = {}) {
  return {
    id: "r1",
    orderId: "o1",
    reason: "hỏng",
    kind: ReturnKind.GOODS,
    refundAmount: 200000,
    status,
    statusText: TEXT[status],
    canEscalate: false,
    autoRefundAt: "",
    cashPart: 0,
    xuPart: 0,
    voucherPart: 0,
    valuedAt: "",
    moneyState: UndoMoneyState.UNSPECIFIED,
    ...over,
  } satisfies ViewOrderReturn;
}

function payment(over: Partial<ViewPaymentTransaction> = {}) {
  return {
    amount: 500000,
    refundedAmount: 0,
    xuAmount: 0,
    refundedXu: 0,
    refunds: [],
    status: PaymentStatus.PAID,
    statusText: "Đã thanh toán",
    ...over,
  } as ViewPaymentTransaction;
}

function renderReturns(
  returns: ViewOrderReturn[],
  opts: { paidOnline?: boolean; payment?: ViewPaymentTransaction | null } = {},
) {
  return render(
    <SellerReturns
      orderId="o1"
      paidOnline={opts.paidOnline ?? true}
      returns={returns}
      payment={opts.payment === undefined ? payment() : opts.payment}
    />,
  );
}

const names = () =>
  screen
    .queryAllByRole("button")
    .map((b) => b.textContent)
    .filter((t) => ["Duyệt", "Từ chối", "Hoàn tiền", PAID].includes(t ?? ""));

beforeEach(() => vi.clearAllMocks());

describe("SellerReturns actions per status", () => {
  it("names a goodwill refund and offers only its cash steps", async () => {
    const { container } = renderReturns(
      [
        ret(ReturnStatus.REFUND_DECIDED, {
          kind: ReturnKind.REFUND_ONLY,
          reason: "",
          moneyState: UndoMoneyState.SELLER_OWES,
          cashPart: 18276,
        }),
      ],
      { paidOnline: false, payment: null },
    );
    expect(screen.getByText("Hoàn tiền thiện chí")).toBeInTheDocument();
    expect(names()).toEqual([PAID]);
    expect(await violations(container)).toEqual([]);
  });

  it.each([
    [ReturnStatus.PENDING, ["Duyệt", "Từ chối"]],
    [ReturnStatus.APPROVED, ["Hoàn tiền", "Từ chối"]],
    [ReturnStatus.REJECTED, []],
    [ReturnStatus.REFUND_DECIDED, []],
  ])("status %s offers %j", (status, expected) => {
    renderReturns([ret(status)]);
    expect(names()).toEqual(expected);
  });

  it("approves from PENDING through the approve action only", async () => {
    vi.mocked(approveReturnAction).mockResolvedValue({ ok: true });
    renderReturns([ret(ReturnStatus.PENDING)]);
    await setupUser().click(screen.getByTestId("return-approve"));
    await waitFor(() =>
      expect(approveReturnAction).toHaveBeenCalledWith("r1", "o1"),
    );
    expect(refundReturnAction).not.toHaveBeenCalled();
    expect(toast.success).toHaveBeenCalled();
  });

  it("rejects a pending return", async () => {
    vi.mocked(rejectReturnAction).mockResolvedValue({ ok: true });
    renderReturns([ret(ReturnStatus.PENDING)]);
    await setupUser().click(screen.getByTestId("return-reject"));
    await waitFor(() =>
      expect(rejectReturnAction).toHaveBeenCalledWith("r1", "o1"),
    );
  });

  it("refunds an APPROVED return only after the confirmation", async () => {
    vi.mocked(refundReturnAction).mockResolvedValue({ ok: true });
    renderReturns([ret(ReturnStatus.APPROVED)]);
    const user = setupUser();
    await user.click(screen.getByTestId("return-refund"));
    expect(refundReturnAction).not.toHaveBeenCalled();
    await user.click(screen.getByTestId("return-refund-confirm"));
    await waitFor(() =>
      expect(refundReturnAction).toHaveBeenCalledWith("r1", "o1"),
    );
  });

  it("toasts the error when the refund is refused (FAILED_PRECONDITION)", async () => {
    vi.mocked(refundReturnAction).mockResolvedValue({
      ok: false,
      error: "return is not approved",
    });
    renderReturns([ret(ReturnStatus.APPROVED)]);
    const user = setupUser();
    await user.click(screen.getByTestId("return-refund"));
    await user.click(screen.getByTestId("return-refund-confirm"));
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith("return is not approved"),
    );
  });

  it("refunds a cash return after a confirmation that names the cash", async () => {
    vi.mocked(refundReturnAction).mockResolvedValue({ ok: true });
    renderReturns([ret(ReturnStatus.APPROVED, { cashPart: 30000 })], {
      paidOnline: false,
    });
    expect(names()).toEqual(["Hoàn tiền", "Từ chối"]);
    const user = setupUser();
    await user.click(screen.getByTestId("return-refund"));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Bạn sẽ trả 30.000₫ tiền mặt cho người mua. Agora không chuyển khoản tiền này.",
    );
    await user.click(screen.getByTestId("return-refund-confirm"));
    await waitFor(() =>
      expect(refundReturnAction).toHaveBeenCalledWith("r1", "o1"),
    );
    expect(reportCashPaidAction).not.toHaveBeenCalled();
  });

  const owed = (moneyState: UndoMoneyState) =>
    ret(ReturnStatus.REFUND_DECIDED, { cashPart: 30000, moneyState });

  it.each([
    [
      UndoMoneyState.SELLER_OWES,
      'Trả 30.000₫ tiền mặt cho người mua, rồi bấm "Đã trả"',
      [PAID],
    ],
    [UndoMoneyState.SELLER_SAYS_PAID, "Chờ người mua xác nhận", []],
    [
      UndoMoneyState.SELLER_OWES_RULED,
      "Agora yêu cầu bạn trả 30.000₫ cho người mua",
      [],
    ],
    [UndoMoneyState.CASH_DONE, "Đã xong khoản tiền mặt", []],
    [UndoMoneyState.CASH_CLOSED, "Agora đã đóng khoản tiền mặt này", []],
  ])(
    "offers to report the cash only while it is owed: %s",
    async (state, text, buttons) => {
      const { container } = renderReturns([owed(state)], { paidOnline: false });
      expect(screen.getByTestId("return-cash-state")).toHaveTextContent(text);
      expect(screen.queryByTestId("return-refund-state")).toBeNull();
      expect(names()).toEqual(buttons);
      expect(await violations(container)).toEqual([]);
    },
  );

  it("reports the cash only after the confirmation, and shows a refusal", async () => {
    vi.mocked(reportCashPaidAction).mockResolvedValue({
      ok: false,
      error: "refused",
    });
    renderReturns([owed(UndoMoneyState.SELLER_OWES)], { paidOnline: false });
    const user = setupUser();
    await user.click(screen.getByTestId("return-cash-paid"));
    expect(reportCashPaidAction).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chỉ xác nhận khi bạn đã trả 30.000₫ cho người mua.",
    );
    await user.click(screen.getByTestId("return-cash-paid-confirm"));
    await waitFor(() =>
      expect(reportCashPaidAction).toHaveBeenCalledWith("r1", "o1"),
    );
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("refused"));
    expect(screen.getByTestId("return-cash-state")).toHaveTextContent(PAID);
  });

  it("names the cash the seller owes and the part that Agora returns", async () => {
    renderReturns(
      [
        ret(ReturnStatus.APPROVED, {
          refundAmount: 50000,
          cashPart: 30000,
          xuPart: 20000,
          voucherPart: 5000,
        }),
        ret(ReturnStatus.APPROVED, { id: "r2", cashPart: 200000 }),
      ],
      { paidOnline: false },
    );
    const [shared, cash] = screen.getAllByTestId("seller-return");
    expect(shared).toHaveTextContent("Tiền mặt bạn trả lại30.000₫");
    expect(shared).toHaveTextContent("Agora trả lại bằng xu20.000 xu");
    expect(shared).toHaveTextContent(
      "Agora thu lại 25.000₫ phần đã hoặc sẽ trả cho bạn",
    );
    expect(cash).not.toHaveTextContent("xu");
    expect(cash).not.toHaveTextContent("Agora");
    await setupUser().click(within(shared).getByTestId("return-refund"));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Bạn sẽ trả 30.000₫ tiền mặt cho người mua",
    );
  });

  it("offers no report for a pending COD return", () => {
    renderReturns([ret(ReturnStatus.PENDING)], { paidOnline: false });
    expect(names()).toEqual(["Duyệt", "Từ chối"]);
  });

  it("dates the automatic approval of a cash refund", () => {
    renderReturns(
      [
        ret(ReturnStatus.APPROVED, {
          cashPart: 30000,
          autoRefundAt: "2026-12-26T03:00:00.000Z",
        }),
      ],
      { paidOnline: false },
    );
    expect(screen.getByTestId("return-auto-refund")).toHaveTextContent(
      "hệ thống sẽ tự chấp nhận hoàn vào",
    );
  });

  it("shows the automatic refund date of an approved return", () => {
    renderReturns([
      ret(ReturnStatus.APPROVED, { autoRefundAt: "2026-12-26T03:00:00.000Z" }),
      ret(ReturnStatus.APPROVED, { id: "r2" }),
    ]);
    const [first, second] = screen.getAllByTestId("seller-return");
    const date = within(first).getByTestId("return-auto-refund");
    expect(date).toHaveTextContent("26/12/2026");
    expect(date).toHaveTextContent("10:00");
    expect(within(second).queryByTestId("return-auto-refund")).toBeNull();
  });
});

describe("SellerReturns refund state", () => {
  const refundOf = (amount: number, requested: number, xuAmount = 0) =>
    payment({
      refundedAmount: amount,
      xuAmount,
      refundedXu: xuAmount,
      refunds: [
        {
          id: "f1",
          source: PaymentRefundSource.RETURN,
          sourceId: "r1",
          requestedAmount: requested,
          amount,
          xuAmount,
          reason: "return_refunded",
          providerStatus: ProviderRefundStatus.SUCCEEDED,
        },
      ],
    });

  it("reads processing until the payment lists the refund", () => {
    renderReturns([ret(ReturnStatus.REFUND_DECIDED)]);
    expect(screen.getByTestId("return-refund-state")).toHaveTextContent(
      "Đang xử lý hoàn tiền",
    );
  });

  it("reads processing and says the payment is unavailable when it cannot be read", () => {
    renderReturns(
      [
        ret(ReturnStatus.APPROVED),
        ret(ReturnStatus.REFUND_DECIDED, { id: "r2" }),
      ],
      {
        payment: null,
      },
    );
    expect(screen.getByTestId("payment-unavailable")).toBeInTheDocument();
    expect(screen.queryByTestId("payment-summary")).toBeNull();
    expect(screen.getByTestId("return-refund-state")).toHaveTextContent(
      "Đang xử lý hoàn tiền",
    );
    // the returns and their actions still render
    expect(names()).toContain("Hoàn tiền");
  });

  it("reads the applied amount once the payment lists the refund", () => {
    renderReturns([ret(ReturnStatus.REFUND_DECIDED)], {
      payment: refundOf(200000, 200000),
    });
    expect(screen.getByTestId("return-refund-state")).toHaveTextContent(
      "Đã hoàn 200.000₫",
    );
    expect(
      within(screen.getByTestId("payment-summary")).getByText(
        "200.000₫ / 500.000₫",
      ),
    ).toBeInTheDocument();
  });

  it("names the money and the xu of a refund", () => {
    renderReturns([ret(ReturnStatus.REFUND_DECIDED)], {
      payment: refundOf(120000, 200000, 80000),
    });
    expect(screen.getByTestId("return-refund-state")).toHaveTextContent(
      "Đã hoàn 120.000₫ và 80.000 xu",
    );
    expect(
      within(screen.getByTestId("payment-summary")).getByText(
        "120.000₫ và 80.000 xu / 500.000₫ và 80.000 xu",
      ),
    ).toBeInTheDocument();
  });

  it("says how much was refunded when the applied amount is lower", () => {
    renderReturns(
      [ret(ReturnStatus.REFUND_DECIDED, { refundAmount: 300000 })],
      {
        payment: refundOf(100000, 300000),
      },
    );
    expect(screen.getByTestId("return-refund-state")).toHaveTextContent(
      "Chỉ hoàn được 100.000₫",
    );
  });
});
