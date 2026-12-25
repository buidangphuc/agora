import type { ViewOrderReturn } from "@/lib/gateway/orders";
import type { ViewPaymentTransaction } from "@/lib/gateway/payment";
import { setupUser } from "@/test/user";
import { ReturnStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentRefundSource,
  PaymentStatus,
  ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { render, screen, waitFor, within } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { SellerReturns } from "./SellerReturns";
import {
  approveReturnAction,
  refundReturnAction,
  rejectReturnAction,
  settleReturnOutsideAction,
} from "./actions";

const SETTLED = "Đã hoàn tiền ngoài hệ thống";

vi.mock("./actions", () => ({
  approveReturnAction: vi.fn(),
  rejectReturnAction: vi.fn(),
  refundReturnAction: vi.fn(),
  settleReturnOutsideAction: vi.fn(),
}));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const TEXT: Record<number, string> = {
  [ReturnStatus.PENDING]: "Chờ duyệt",
  [ReturnStatus.APPROVED]: "Đã duyệt",
  [ReturnStatus.REJECTED]: "Đã từ chối",
  [ReturnStatus.REFUNDED]: "Đã hoàn tiền",
  [ReturnStatus.SETTLED_OUTSIDE]: SETTLED,
};

function ret(status: ReturnStatus, over: Partial<ViewOrderReturn> = {}) {
  return {
    id: "r1",
    orderId: "o1",
    reason: "hỏng",
    refundAmount: 200000,
    status,
    statusText: TEXT[status],
    canEscalate: false,
    autoRefundAt: "",
    cashPart: 0,
    xuPart: 0,
    voucherPart: 0,
    valuedAt: "",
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
    .filter((t) =>
      ["Duyệt", "Từ chối", "Hoàn tiền", SETTLED].includes(t ?? ""),
    );

beforeEach(() => vi.clearAllMocks());

describe("SellerReturns actions per status", () => {
  it.each([
    [ReturnStatus.PENDING, ["Duyệt", "Từ chối"]],
    [ReturnStatus.APPROVED, ["Hoàn tiền", "Từ chối"]],
    [ReturnStatus.REJECTED, []],
    [ReturnStatus.REFUNDED, []],
    [ReturnStatus.SETTLED_OUTSIDE, []],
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

  it("closes an approved COD return as refunded outside the system", async () => {
    vi.mocked(settleReturnOutsideAction).mockResolvedValue({ ok: true });
    const { rerender } = renderReturns([ret(ReturnStatus.APPROVED)], {
      paidOnline: false,
    });
    expect(screen.getByTestId("return-status")).toHaveTextContent("Đã duyệt");
    expect(names()).toEqual([SETTLED, "Từ chối"]);

    const user = setupUser();
    await user.click(screen.getByTestId("return-settle"));
    expect(settleReturnOutsideAction).not.toHaveBeenCalled();
    await user.click(screen.getByTestId("return-settle-confirm"));
    await waitFor(() =>
      expect(settleReturnOutsideAction).toHaveBeenCalledWith("r1", "o1"),
    );
    expect(refundReturnAction).not.toHaveBeenCalled();
    expect(toast.success).toHaveBeenCalled();

    rerender(
      <SellerReturns
        orderId="o1"
        paidOnline={false}
        returns={[ret(ReturnStatus.SETTLED_OUTSIDE)]}
        payment={payment()}
      />,
    );
    expect(screen.getByTestId("return-status")).toHaveTextContent(SETTLED);
    expect(names()).toEqual([]);
  });

  it("toasts the error when the outside settlement is refused", async () => {
    vi.mocked(settleReturnOutsideAction).mockResolvedValue({
      ok: false,
      error: "return is not approved",
    });
    renderReturns([ret(ReturnStatus.APPROVED)], { paidOnline: false });
    const user = setupUser();
    await user.click(screen.getByTestId("return-settle"));
    await user.click(screen.getByTestId("return-settle-confirm"));
    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith("return is not approved"),
    );
    expect(toast.success).not.toHaveBeenCalled();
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
    await setupUser().click(within(shared).getByTestId("return-settle"));
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chỉ xác nhận khi bạn đã trả 30.000₫ cho người mua",
    );
  });

  it("offers no reject once the xu of a COD return are back", () => {
    renderReturns(
      [
        ret(ReturnStatus.APPROVED, {
          xuPart: 20000,
          valuedAt: "2026-12-25T03:00:00.000Z",
        }),
      ],
      { paidOnline: false },
    );
    expect(names()).toEqual([SETTLED]);
  });

  it("offers no outside settlement for a pending COD return", () => {
    renderReturns([ret(ReturnStatus.PENDING)], { paidOnline: false });
    expect(names()).toEqual(["Duyệt", "Từ chối"]);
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
    renderReturns([ret(ReturnStatus.REFUNDED)]);
    expect(screen.getByTestId("return-refund-state")).toHaveTextContent(
      "Đang xử lý hoàn tiền",
    );
  });

  it("reads processing and says the payment is unavailable when it cannot be read", () => {
    renderReturns(
      [ret(ReturnStatus.APPROVED), ret(ReturnStatus.REFUNDED, { id: "r2" })],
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
    renderReturns([ret(ReturnStatus.REFUNDED)], {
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
    renderReturns([ret(ReturnStatus.REFUNDED)], {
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
    renderReturns([ret(ReturnStatus.REFUNDED, { refundAmount: 300000 })], {
      payment: refundOf(100000, 300000),
    });
    expect(screen.getByTestId("return-refund-state")).toHaveTextContent(
      "Chỉ hoàn được 100.000₫",
    );
  });
});
