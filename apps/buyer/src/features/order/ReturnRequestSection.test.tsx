import { createDisputeAction } from "@/features/dispute/actions";
import type { ViewDispute } from "@/lib/gateway/disputes";
import type { ViewOrderReturn } from "@/lib/gateway/orders";
import { setupUser } from "@/test/user";
import {
  ReturnKind,
  ReturnReason,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, waitFor } from "@testing-library/react";
import type React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ReturnRequestSection } from "./ReturnRequestSection";
import { ReturnStateProvider } from "./ReturnState";
import {
  confirmCashReceivedAction,
  createReturnRequestAction,
} from "./actions";

vi.mock("./actions", () => ({
  createReturnRequestAction: vi.fn(),
  confirmCashReceivedAction: vi.fn(),
}));

vi.mock("@/features/dispute/actions", () => ({
  createDisputeAction: vi.fn(),
  resolveDisputeAction: vi.fn(),
}));

const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const pendingReturn = {
  id: "r1",
  orderId: "o1",
  reason: "hỏng",
  kind: ReturnKind.GOODS as ViewOrderReturn["kind"],
  refundAmount: 50000,
  status: ReturnStatus.PENDING,
  statusText: "Chờ duyệt",
  canEscalate: false,
  autoRefundAt: "",
  cashPart: 0,
  xuPart: 0,
  voucherPart: 0,
  valuedAt: "",
  moneyState: UndoMoneyState.UNSPECIFIED,
};

const rejectedReturn = {
  ...pendingReturn,
  status: ReturnStatus.REJECTED,
  statusText: "Đã từ chối",
  canEscalate: true,
};

const dispute = (over: Partial<ViewDispute> = {}): ViewDispute => ({
  id: "d1",
  orderId: "o1",
  claimantId: "b1",
  defendantId: "seller-1",
  reason: "Người bán từ chối vô lý",
  resolution: "",
  returnId: "r1",
  evidenceUrls: [],
  status: "OPEN",
  ruling: "",
  createdAt: "2026-10-22T00:00:00.000Z",
  ...over,
});

const ESCALATE = { name: "Khiếu nại lên Agora" };

function escalable(
  props: Partial<React.ComponentProps<typeof ReturnRequestSection>> = {},
) {
  return (
    <ReturnRequestSection
      orderId="o1"
      orderTotal={50000}
      sellerId="seller-1"
      initialReturns={[rejectedReturn]}
      {...props}
    />
  );
}

beforeEach(() => vi.clearAllMocks());

async function openModal(user: ReturnType<typeof setupUser>) {
  await user.click(screen.getByRole("button", { name: "Yêu cầu trả hàng" }));
}

describe("ReturnRequestSection", () => {
  it("offers a return below goodwill refunds, limited to what is left", async () => {
    render(
      escalable({
        canRequest: true,
        directRefunded: 20000,
        initialReturns: [
          {
            ...pendingReturn,
            kind: ReturnKind.REFUND_ONLY,
            refundAmount: 20000,
            status: ReturnStatus.REFUND_DECIDED,
          },
        ],
      }),
    );
    await openModal(setupUser());
    expect(screen.getByTestId("return-amount")).toHaveValue(30000);
  });

  it("limits an online order to what a goodwill refund left without a row", async () => {
    render(
      escalable({
        canRequest: true,
        directRefunded: 20000,
        initialReturns: [],
      }),
    );
    await openModal(setupUser());
    expect(screen.getByTestId("return-amount")).toHaveValue(30000);
  });

  it("offers no return on an online order given back in full", () => {
    render(
      escalable({
        canRequest: true,
        directRefunded: 50000,
        initialReturns: [],
      }),
    );
    expect(
      screen.queryByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toBeNull();
  });

  it("names a goodwill refund and offers only its cash steps", async () => {
    const { container } = render(
      <ReturnRequestSection
        orderId="o1"
        orderTotal={392000}
        initialReturns={[
          {
            ...pendingReturn,
            kind: ReturnKind.REFUND_ONLY,
            reason: "",
            status: ReturnStatus.REFUND_DECIDED,
            statusText: "Đã chấp nhận hoàn tiền",
            moneyState: UndoMoneyState.SELLER_OWES,
            cashPart: 18276,
          },
        ]}
      />,
    );
    expect(screen.getByText("Hoàn tiền thiện chí")).toBeInTheDocument();
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Đã nhận tiền",
    ]);
    expect(await violations(container)).toEqual([]);
  });

  it("shows Empty without a request action when the order is not eligible", () => {
    render(<ReturnRequestSection orderId="o1" orderTotal={50000} />);
    expect(screen.getByTestId("return-section")).toBeInTheDocument();
    expect(screen.getByText("Chưa có yêu cầu trả hàng")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toBeNull();
  });

  it("submits a return request from the Modal and then shows its status", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: true,
      data: pendingReturn,
    });

    render(<ReturnRequestSection orderId="o1" orderTotal={50000} canRequest />);
    const user = setupUser();
    await openModal(user);
    await user.selectOptions(screen.getByTestId("return-reason"), "defective");
    await user.click(screen.getByTestId("return-submit"));

    await waitFor(() =>
      expect(createReturnRequestAction).toHaveBeenCalledWith(
        "o1",
        "Sản phẩm bị lỗi / hư hỏng",
        50000,
        ReturnReason.DEFECTIVE,
      ),
    );
    expect(await screen.findByTestId("return-status")).toHaveTextContent(
      "Chờ duyệt",
    );
    expect(toast.success).toHaveBeenCalled();
    expect(screen.queryByTestId("return-submit")).toBeNull();
  });

  it("blocks an invalid form with inline errors and calls no action", async () => {
    render(<ReturnRequestSection orderId="o1" orderTotal={50000} canRequest />);
    const user = setupUser();
    await openModal(user);
    await user.click(screen.getByTestId("return-submit"));
    expect(
      screen.getByText("Vui lòng chọn lý do trả hàng."),
    ).toBeInTheDocument();

    await user.selectOptions(
      screen.getByTestId("return-reason"),
      "changed_mind",
    );
    await user.clear(screen.getByTestId("return-amount"));
    await user.type(screen.getByTestId("return-amount"), "60000");
    await user.click(screen.getByTestId("return-submit"));
    expect(
      screen.getByText("Số tiền hoàn không được vượt quá tổng đơn hàng."),
    ).toBeInTheDocument();
    expect(createReturnRequestAction).not.toHaveBeenCalled();
    expect(screen.getByTestId("return-submit")).toBeInTheDocument();
  });

  it("requires a description for 'other'", async () => {
    render(<ReturnRequestSection orderId="o1" orderTotal={50000} canRequest />);
    const user = setupUser();
    await openModal(user);
    await user.selectOptions(screen.getByTestId("return-reason"), "other");
    await user.click(screen.getByTestId("return-submit"));
    expect(screen.getByText("Vui lòng mô tả lý do.")).toBeInTheDocument();
    await user.type(screen.getByTestId("return-reason-detail"), "hỏng");
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: true,
      data: pendingReturn,
    });
    await user.click(screen.getByTestId("return-submit"));
    await waitFor(() =>
      expect(createReturnRequestAction).toHaveBeenCalledWith(
        "o1",
        "hỏng",
        50000,
        ReturnReason.OTHER,
      ),
    );
  });

  it("keeps the Modal open and toasts the error when the action fails", async () => {
    vi.mocked(createReturnRequestAction).mockResolvedValue({
      ok: false,
      error: "boom",
    });
    render(<ReturnRequestSection orderId="o1" orderTotal={50000} canRequest />);
    const user = setupUser();
    await openModal(user);
    await user.selectOptions(
      screen.getByTestId("return-reason"),
      "changed_mind",
    );
    await user.click(screen.getByTestId("return-submit"));

    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("boom"));
    expect(screen.getByTestId("return-submit")).toBeEnabled();
    expect(screen.queryByTestId("return-status")).toBeNull();
  });

  it("disables the form and the submit button while pending", async () => {
    let resolve: (
      v: Awaited<ReturnType<typeof createReturnRequestAction>>,
    ) => void = () => {};
    vi.mocked(createReturnRequestAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    render(<ReturnRequestSection orderId="o1" orderTotal={50000} canRequest />);
    const user = setupUser();
    await openModal(user);
    await user.selectOptions(
      screen.getByTestId("return-reason"),
      "changed_mind",
    );
    await user.click(screen.getByTestId("return-submit"));

    await waitFor(() =>
      expect(screen.getByTestId("return-submit")).toBeDisabled(),
    );
    expect(screen.getByTestId("return-reason")).toBeDisabled();
    expect(screen.getByTestId("return-amount")).toBeDisabled();

    resolve({ ok: true, data: pendingReturn });
    expect(await screen.findByTestId("return-status")).toBeInTheDocument();
  });

  it.each([
    [ReturnStatus.PENDING, "Chờ duyệt"],
    [ReturnStatus.APPROVED, "Đã duyệt"],
    [ReturnStatus.REJECTED, "Đã từ chối"],
    [ReturnStatus.REFUND_DECIDED, "Đã chấp nhận hoàn tiền"],
  ])("lists a return in status %s with no refund button", (status, text) => {
    render(
      <ReturnRequestSection
        orderId="o1"
        orderTotal={50000}
        initialReturns={[{ ...pendingReturn, status, statusText: text }]}
      />,
    );
    expect(screen.getByTestId("return-status")).toHaveTextContent(text);
    expect(screen.queryByRole("button", { name: /Hoàn tiền/ })).toBeNull();
    expect(screen.queryByTestId("return-refund")).toBeNull();
  });

  it("dates the refund online and the latest approval of a cash refund", () => {
    const approved = {
      ...pendingReturn,
      status: ReturnStatus.APPROVED,
      statusText: "Đã duyệt",
      autoRefundAt: "2026-12-26T03:00:00.000Z",
    };
    render(
      <ReturnRequestSection
        orderId="o1"
        orderTotal={50000}
        initialReturns={[approved, { ...approved, id: "r2", cashPart: 30000 }]}
      />,
    );
    const [online, cash] = screen.getAllByTestId("return-auto-refund");
    expect(online).toHaveTextContent("Hoàn tiền chậm nhất vào");
    expect(online).toHaveTextContent("26/12/2026");
    expect(online).toHaveTextContent("10:00");
    expect(cash).toHaveTextContent("Được chấp nhận hoàn chậm nhất vào");
  });

  const cashReturn = (moneyState: UndoMoneyState) => ({
    ...pendingReturn,
    status: ReturnStatus.REFUND_DECIDED,
    statusText: "Đã chấp nhận hoàn tiền",
    cashPart: 30000,
    moneyState,
  });
  const RECEIVED = { name: "Đã nhận tiền" };

  it.each([
    [UndoMoneyState.SELLER_OWES, "Người bán cần trả bạn 30.000₫ tiền mặt", 1],
    [UndoMoneyState.SELLER_SAYS_PAID, "Người bán báo đã trả 30.000₫", 1],
    [
      UndoMoneyState.SELLER_OWES_RULED,
      "Agora yêu cầu người bán trả bạn 30.000₫",
      1,
    ],
    [UndoMoneyState.CASH_DONE, "Đã xong khoản tiền mặt", 0],
    [UndoMoneyState.CASH_CLOSED, "Agora đã đóng khoản tiền mặt này", 0],
  ])(
    "offers to confirm the cash while it is open: %s",
    async (state, text, buttons) => {
      const { container } = render(
        <ReturnRequestSection
          orderId="o1"
          orderTotal={50000}
          initialReturns={[cashReturn(state)]}
        />,
      );
      expect(screen.getByTestId("return-cash-state")).toHaveTextContent(text);
      expect(screen.queryAllByRole("button", RECEIVED)).toHaveLength(buttons);
      expect(await violations(container)).toEqual([]);
    },
  );

  it("confirms the cash only after the confirmation and shows the new state", async () => {
    vi.mocked(confirmCashReceivedAction).mockResolvedValue({
      ok: true,
      data: cashReturn(UndoMoneyState.CASH_DONE),
    });
    render(
      <ReturnRequestSection
        orderId="o1"
        orderTotal={50000}
        initialReturns={[cashReturn(UndoMoneyState.SELLER_SAYS_PAID)]}
      />,
    );
    const user = setupUser();
    await user.click(screen.getByTestId("return-cash-received"));
    expect(confirmCashReceivedAction).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chỉ xác nhận khi bạn đã nhận đủ 30.000₫.",
    );
    await user.click(screen.getByTestId("return-cash-received-confirm"));
    await waitFor(() =>
      expect(confirmCashReceivedAction).toHaveBeenCalledWith("o1", "r1"),
    );
    await waitFor(() =>
      expect(screen.getByTestId("return-cash-state")).toHaveTextContent(
        "Đã xong khoản tiền mặt",
      ),
    );
    expect(screen.queryByRole("button", RECEIVED)).toBeNull();
  });

  it("shows a refused confirmation and takes the state the server sends", async () => {
    vi.mocked(confirmCashReceivedAction).mockResolvedValue({
      ok: false,
      error: "refused",
    });
    const section = (state: UndoMoneyState) => (
      <ReturnStateProvider initialReturns={[cashReturn(state)]}>
        <ReturnRequestSection orderId="o1" orderTotal={50000} />
      </ReturnStateProvider>
    );
    const { rerender } = render(section(UndoMoneyState.SELLER_OWES));
    const user = setupUser();
    await user.click(screen.getByTestId("return-cash-received"));
    await user.click(screen.getByTestId("return-cash-received-confirm"));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith("refused"));
    rerender(section(UndoMoneyState.CASH_CLOSED));
    expect(screen.getByTestId("return-cash-state")).toHaveTextContent(
      "Agora đã đóng khoản tiền mặt này",
    );
  });

  it("lists every return of the order", () => {
    render(
      <ReturnRequestSection
        orderId="o1"
        orderTotal={50000}
        initialReturns={[
          pendingReturn,
          { ...pendingReturn, id: "r2", statusText: "Đã duyệt" },
        ]}
      />,
    );
    expect(screen.getAllByTestId("return-status")).toHaveLength(2);
  });

  it("shows a return created elsewhere through the shared provider", () => {
    render(
      <ReturnStateProvider initialReturns={[pendingReturn]}>
        <ReturnRequestSection orderId="o1" orderTotal={50000} />
      </ReturnStateProvider>,
    );
    expect(screen.getByTestId("return-status")).toHaveTextContent("Chờ duyệt");
  });

  it("says which xu came back", () => {
    const { rerender } = render(
      <ReturnRequestSection
        orderId="o1"
        orderTotal={100000}
        initialReturns={[
          {
            ...pendingReturn,
            status: ReturnStatus.APPROVED,
            cashPart: 30000,
            xuPart: 20000,
            valuedAt: "2026-12-25T03:00:00.000Z",
          },
        ]}
      />,
    );
    const BACK = "20.000 xu đã được trả về tài khoản xu của bạn";
    const section = screen.getByTestId("return-section");
    expect(section).toHaveTextContent(BACK);
    expect(section).toHaveTextContent("30.000₫ tiền mặt và 20.000 xu");
    rerender(
      <ReturnRequestSection
        key="waiting"
        orderId="o1"
        orderTotal={100000}
        initialReturns={[{ ...pendingReturn, cashPart: 30000, xuPart: 20000 }]}
      />,
    );
    expect(screen.getByTestId("return-section")).not.toHaveTextContent(BACK);
  });

  describe("escalation to Agora", () => {
    it.each([
      [ReturnStatus.REFUND_DECIDED, "Chưa nhận được tiền", "chưa trả tiền"],
      [ReturnStatus.APPROVED, "Chưa nhận được tiền", "chưa trả tiền"],
      [ReturnStatus.REJECTED, "Khiếu nại lên Agora", "không đồng ý"],
    ])(
      "names the claim of an escalable return in status %i",
      async (status, label, description) => {
        const user = setupUser();
        render(
          escalable({
            initialReturns: [{ ...rejectedReturn, status }],
            disputes: [],
          }),
        );
        await user.click(screen.getByRole("button", { name: label }));
        const dialog = screen.getByRole("dialog", { name: label });
        expect(dialog).toHaveTextContent(description);
      },
    );

    it("tells the winner of a claim on a cash return that Agora holds no cash", () => {
      render(
        escalable({
          initialReturns: [
            {
              ...rejectedReturn,
              status: ReturnStatus.REFUND_DECIDED,
              moneyState: UndoMoneyState.SELLER_SAYS_PAID,
              canEscalate: false,
            },
          ],
          disputes: [dispute({ status: "RESOLVED", ruling: "BUYER_FAVOUR" })],
        }),
      );
      expect(screen.getByTestId("dispute-item")).toHaveTextContent(
        "Agora không giữ tiền của đơn COD nên không thể hoàn thay người bán",
      );
    });

    it("[Button is shown on an escalable return] shows the escalate button when canEscalate and no open dispute", () => {
      render(escalable({ disputes: [] }));
      expect(screen.getAllByRole("button", ESCALATE)).toHaveLength(1);
    });

    it("[Button is hidden when the return cannot be escalated] hides the escalate button when canEscalate is false", () => {
      render(
        escalable({
          initialReturns: [{ ...rejectedReturn, canEscalate: false }],
          disputes: [],
        }),
      );
      expect(screen.queryByRole("button", ESCALATE)).toBeNull();
    });

    it.each(["OPEN", "INVESTIGATING"] as const)(
      "[Button is hidden while a dispute is open for the return] hides the escalate button while a dispute is %s",
      (status) => {
        render(escalable({ disputes: [dispute({ status })] }));
        expect(screen.queryByRole("button", ESCALATE)).toBeNull();
        expect(screen.getAllByTestId("dispute-item")).toHaveLength(1);
      },
    );

    it("[Button is hidden while a dispute is open for the return] an open dispute of another return does not hide it", () => {
      render(escalable({ disputes: [dispute({ returnId: "r-other" })] }));
      expect(screen.getAllByRole("button", ESCALATE)).toHaveLength(1);
    });

    it("[A closed dispute does not hide the button forever] shows the escalate button after a closed dispute", () => {
      render(
        escalable({
          disputes: [
            dispute({ id: "d2", status: "REJECTED" }),
            dispute({
              id: "d3",
              status: "RESOLVED",
            }),
          ],
        }),
      );
      expect(screen.getAllByRole("button", ESCALATE)).toHaveLength(1);
    });

    it("[Escalation creates a dispute] shows the created dispute as Đang chờ xử lý and hides the button", async () => {
      vi.mocked(createDisputeAction).mockResolvedValue({
        ok: true,
        data: dispute(),
      });
      render(escalable({ disputes: [] }));
      const user = setupUser();
      await user.click(screen.getByRole("button", ESCALATE));
      await user.type(
        screen.getByTestId("dispute-reason"),
        "Người bán từ chối vô lý",
      );
      await user.click(screen.getByTestId("dispute-submit"));

      await waitFor(() =>
        expect(createDisputeAction).toHaveBeenCalledWith({
          orderId: "o1",
          defendantId: "seller-1",
          returnId: "r1",
          reason: "Người bán từ chối vô lý",
        }),
      );
      expect(createDisputeAction).toHaveBeenCalledTimes(1);
      const items = await screen.findAllByTestId("dispute-item");
      expect(items).toHaveLength(1);
      expect(items[0]).toHaveTextContent("Đang chờ xử lý");
      expect(screen.queryByRole("button", ESCALATE)).toBeNull();
    });

    it("[Server says the return cannot be escalated] a refusal adds no dispute and keeps the button", async () => {
      vi.mocked(createDisputeAction).mockResolvedValue({
        ok: false,
        error: "Yêu cầu trả hàng này chưa thể khiếu nại.",
      });
      render(escalable({ disputes: [] }));
      const user = setupUser();
      await user.click(screen.getByRole("button", ESCALATE));
      await user.type(screen.getByTestId("dispute-reason"), "lý do");
      await user.click(screen.getByTestId("dispute-submit"));

      expect(
        await screen.findByText("Yêu cầu trả hàng này chưa thể khiếu nại."),
      ).toBeInTheDocument();
      expect(screen.queryAllByTestId("dispute-item")).toHaveLength(0);
    });

    it("[Dispute list failure leaves the order page intact] shows the list error and still lists the returns", () => {
      render(escalable({ disputes: [], disputesFailed: true }));
      expect(
        screen.getByText("Không tải được danh sách khiếu nại."),
      ).toBeInTheDocument();
      expect(screen.getByTestId("return-status")).toHaveTextContent(
        "Đã từ chối",
      );
    });

    it("[Order has no disputes] shows the empty dispute section by default", () => {
      render(escalable());
      expect(screen.getByText("Chưa có khiếu nại")).toBeInTheDocument();
    });
  });
});
