import { CaseCloseReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  act,
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { OrderUndo } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  ReturnKind,
  ReturnReason,
  UndoAction,
  UndoBearer,
  UndoChannel,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  type ViewUndo,
  mapUndo,
  undoBadge,
  undoFacts,
  undoSentence,
} from "@fe-platform/contract/views/undos";
import { violations } from "@fe-platform/ui/testing/axe";

import { quoteUndoAction } from "@/features/undos/actions";
import type { StaffReturnRow } from "@/lib/gateway/orders";

import { ReturnQueueView } from "./ReturnQueueView";
import { closeCashClaimAction, decideReturnAction } from "./actions";
import { parseReturnFilters } from "./domain/orderFilters";

vi.mock("./actions", () => ({
  decideReturnAction: vi.fn(),
  closeCashClaimAction: vi.fn(),
}));
vi.mock("@/features/undos/actions", () => ({
  quoteUndoAction: vi.fn(),
  retryUndoBookingAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const row = (
  orderId: string,
  undo: Partial<ViewUndo> = {},
): StaffReturnRow => ({
  id: `r-${orderId}`,
  orderId,
  undo: {
    ...mapUndo(new OrderUndo()),
    key: `r-${orderId}`,
    returnId: `r-${orderId}`,
    orderId,
    kind: UndoKind.RETURN,
    stage: UndoStage.REFUND_SCHEDULED,
    channel: UndoChannel.PROVIDER,
    openedAt: "2026-12-25T00:00:00.000Z",
    returnNote: "Hàng lỗi",
    money: 10000,
    actions: [UndoAction.REJECT, UndoAction.REFUND_NOW],
    ...undo,
  },
});

const buttons = (orderId: string) =>
  within(screen.getByRole("row", { name: new RegExp(orderId) }))
    .queryAllByRole("button")
    .map((b) => b.textContent);

const queue = (rows: StaffReturnRow[], canDecide = true) => (
  <ReturnQueueView
    rows={rows}
    nextCursor=""
    filters={parseReturnFilters({ status: "approved" })}
    canDecide={canDecide}
    canRetry={false}
    canCloseHold={false}
    linkOrder={false}
  />
);

const CLOSE = "Đóng khoản tiền mặt";

const owed = (stage: UndoStage, actions: UndoAction[]) =>
  row("cash", {
    stage,
    actions,
    channel: UndoChannel.SELLER_CASH,
    money: 30000,
  });

const quote = {
  asked: 10000,
  money: 10000,
  xu: 2000,
  goods: 0,
  shipping: 0,
  platformVoucher: 0,
  channel: UndoChannel.UNSPECIFIED,
  goodsLeft: 10000,
  shippingLeft: 0,
};

describe("ReturnQueueView", () => {
  it("draws what the row allows", async () => {
    const stages = Object.values(UndoStage).filter(
      (v): v is UndoStage => typeof v === "number",
    );
    const rows = stages.map((stage) =>
      row(`stage${stage}-`, {
        stage,
        asked: 30000,
        borneBy: UndoBearer.AGORA,
        actions: [UndoAction.APPROVE, UndoAction.REQUEST_RETURN],
      }),
    );
    const { rerender, container } = render(queue(rows));
    for (const { undo } of rows) {
      const stage = undo.stage;
      const found = screen.getByRole("row", {
        name: new RegExp(`stage${stage}-`),
      });
      expect(within(found).getByTestId("undo-badge").textContent).toBe(
        undoBadge(stage, "vi", "staff"),
      );
      expect(within(found).getByTestId("undo-sentence").textContent).toBe(
        undoSentence(undo, "staff", PaymentMethod.UNSPECIFIED),
      );
      for (const fact of undoFacts(undo, "staff")) {
        expect(within(found).getByText(fact)).toBeInTheDocument();
      }
      expect(buttons(`stage${stage}-`)).toEqual(
        stage === UndoStage.UNSPECIFIED ? [] : ["Duyệt"],
      );
    }
    expect(await violations(container)).toEqual([]);
    rerender(queue(rows, false));
    expect(screen.queryAllByRole("button", { name: "Duyệt" })).toEqual([]);
  }, 30_000);

  it("offers to close a dispute hold only with its right", () => {
    const rows = [
      row("held", {
        stage: UndoStage.IN_DISPUTE,
        actions: [UndoAction.CLOSE_DISPUTE_HOLD],
      }),
    ];
    const view = (canCloseHold: boolean) => (
      <ReturnQueueView
        rows={rows}
        nextCursor=""
        filters={parseReturnFilters({ status: "approved" })}
        canDecide={false}
        canRetry={false}
        canCloseHold={canCloseHold}
        linkOrder={false}
      />
    );
    const button = () => screen.queryByTestId("undo-action-close-hold");
    const { rerender } = render(view(true));
    expect(button()).not.toBeNull();
    rerender(view(false));
    expect(button()).toBeNull();
  });

  it("names a goodwill refund and offers only its cash steps", async () => {
    const { container } = render(
      queue([
        row("cash", {
          stage: UndoStage.SELLER_OWES_CASH,
          actions: [UndoAction.CLOSE_CASH],
          channel: UndoChannel.SELLER_CASH,
          money: 30000,
          kind: UndoKind.GOODWILL,
          returnNote: "",
        }),
      ]),
    );
    expect(screen.getByRole("row", { name: /cash/ })).toHaveTextContent(
      "Hoàn tiền thiện chí",
    );
    expect(buttons("cash")).toEqual([CLOSE]);
    expect(await violations(container)).toEqual([]);
  });

  it("offers the ending that fits the payment", () => {
    render(
      queue([row("online"), row("cash", { channel: UndoChannel.SELLER_CASH })]),
    );
    expect(buttons("online")).toEqual(["Từ chối", "Hoàn tiền"]);
    expect(buttons("cash")).toEqual(["Từ chối", "Hoàn tiền"]);
    expect(screen.getByRole("row", { name: /online/ })).toHaveTextContent(
      "Trực tuyến",
    );
    expect(screen.getByRole("row", { name: /cash/ })).toHaveTextContent(
      "Khi nhận hàng",
    );
    expect(screen.queryByRole("link", { name: "online" })).toBeNull();
  });

  it.each([
    [
      UndoStage.SELLER_OWES_CASH,
      "Người bán chưa trả 30.000đ tiền mặt.",
      [UndoAction.CLOSE_CASH],
      [CLOSE],
    ],
    [UndoStage.SELLER_SAYS_PAID, "Người bán báo đã trả 30.000đ", [], []],
    [
      UndoStage.SELLER_OWES_RULED,
      "Người bán phải trả 30.000đ theo phán quyết.",
      [UndoAction.CLOSE_CASH],
      [CLOSE],
    ],
    [UndoStage.UNDO_DONE, "Khoản hoàn này đã xong.", [], []],
    [UndoStage.CASH_CLOSED, "Đã đóng khoản tiền mặt 30.000đ.", [], []],
  ])(
    "offers to close the cash only while it is owed: %s",
    async (stage, text, actions, expected) => {
      const { container } = render(queue([owed(stage, actions)]));
      expect(screen.getByRole("row", { name: /cash/ })).toHaveTextContent(text);
      expect(buttons("cash")).toEqual(expected);
      expect(await violations(container)).toEqual([]);
    },
  );

  it("closes the cash only with a note and shows a refusal", async () => {
    vi.mocked(closeCashClaimAction).mockResolvedValue({
      ok: false,
      error: "refused",
    });
    render(queue([owed(UndoStage.SELLER_OWES_CASH, [UndoAction.CLOSE_CASH])]));
    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: CLOSE }));
    const dialog = screen.getByRole("dialog");
    const confirm = within(dialog).getByRole("button", { name: "Xác nhận" });
    expect(confirm).toBeDisabled();
    await user.selectOptions(
      within(dialog).getByRole("combobox"),
      String(CaseCloseReason.OTHER),
    );
    expect(confirm).toBeDisabled();
    expect(closeCashClaimAction).not.toHaveBeenCalled();
    await user.type(
      within(dialog).getByLabelText(/^Ghi chú/),
      "không liên lạc",
    );
    await user.click(confirm);
    await waitFor(() =>
      expect(closeCashClaimAction).toHaveBeenCalledWith(
        "r-cash",
        CaseCloseReason.OTHER,
        "không liên lạc",
      ),
    );
    await waitFor(() => expect(dialog).toHaveTextContent("refused"));
  });

  it("confirms a refund with the amounts of the quote", async () => {
    vi.mocked(quoteUndoAction)
      .mockResolvedValueOnce({ status: "unavailable" })
      .mockResolvedValue({ status: "ok", quote });
    vi.mocked(decideReturnAction).mockResolvedValue({
      ok: true,
      data: { message: "ok" },
    });
    const user = userEvent.setup();
    render(queue([row("online")]));
    await user.click(screen.getByRole("button", { name: "Hoàn tiền" }));
    const dialog = screen.getByRole("dialog");
    const confirm = within(dialog).getByRole("button", {
      name: "Xác nhận hoàn tiền",
    });
    await waitFor(() =>
      expect(dialog).toHaveTextContent("Chưa tính được số tiền hoàn."),
    );
    expect(confirm).toBeDisabled();
    expect(dialog).not.toHaveTextContent("đ cho người mua");
    await user.click(within(dialog).getByRole("button", { name: "Thử lại" }));
    await waitFor(() =>
      expect(dialog).toHaveTextContent("Người mua nhận lại10.000đ và 2.000 xu"),
    );
    expect(quoteUndoAction).toHaveBeenLastCalledWith({
      orderId: "online",
      returnId: "r-online",
    });
    expect(await violations(document.body)).toEqual([]);
    await act(() => user.click(confirm));
    expect(decideReturnAction).toHaveBeenCalledWith("r-online", "refund");
  });

  const FEE = "Trong đó có 32.000đ phí vận chuyển.";
  const WITHOUT_GOODS =
    "Không gồm phí vận chuyển. Phí này chỉ được hoàn bằng hoàn tiền thiện chí. Người mua không thể gửi thêm yêu cầu trả hàng cho đơn này.";

  const cellOf = (orderId: string, column: string) => {
    const heads = screen.getAllByRole("columnheader").map((h) => h.textContent);
    const found = screen.getByRole("row", { name: new RegExp(orderId) });
    return within(found).getAllByRole("cell")[
      heads.indexOf(column)
    ] as HTMLElement;
  };

  const lines = [
    {
      orderItemId: "i-1",
      title: "Áo thun",
      variantName: "Đỏ",
      quantity: 2,
      goodsValue: 0,
      restock: null,
    },
  ];

  const pending = {
    stage: UndoStage.RETURN_WAITING_SELLER,
    returnKind: ReturnKind.GOODS,
    returnReason: ReturnReason.DEFECTIVE,
    lines,
    money: 429000,
    shipping: 32000,
    actions: [UndoAction.APPROVE],
  };

  it("names the claim and the fee at every width", async () => {
    const { container } = render(queue([row("fee", pending)]));
    expect(
      screen.getAllByRole("columnheader").map((h) => h.textContent),
    ).toEqual(expect.arrayContaining(["Đơn hàng", "Yêu cầu"]));
    const claim = cellOf("fee", "Yêu cầu");
    expect(claim).toHaveTextContent("Trả hàng");
    expect(claim).toHaveTextContent("Áo thun (Đỏ) × 2");
    expect(claim.className).not.toContain("hidden");
    expect(cellOf("fee", "Số tiền")).toHaveTextContent(FEE);
    expect(screen.getAllByText(FEE)).toHaveLength(1);
    expect(buttons("fee")).toEqual(["Duyệt"]);
    expect(await violations(container)).toEqual([]);
  });

  it("says what a claim without goods excludes", () => {
    render(
      queue([
        row("money", {
          ...pending,
          returnKind: ReturnKind.REFUND_ONLY,
          lines: [],
          shipping: 0,
        }),
      ]),
    );
    expect(cellOf("money", "Yêu cầu").textContent).toBe(
      "Hoàn tiền, không trả hàng",
    );
    expect(cellOf("money", "Số tiền")).toHaveTextContent(WITHOUT_GOODS);
  });

  it("names the reason and keeps the note below it", () => {
    render(
      queue([
        row("noted", pending),
        row("bare", { ...pending, returnNote: "" }),
      ]),
    );
    expect(cellOf("noted", "Lý do").textContent).toBe(
      "sản phẩm bị lỗiHàng lỗi",
    );
    expect(cellOf("bare", "Lý do").textContent).toBe("sản phẩm bị lỗi");
  });
});
