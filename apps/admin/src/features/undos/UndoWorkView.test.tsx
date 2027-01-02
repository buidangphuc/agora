import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import { CaseCloseReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  cleanup,
  fireEvent,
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
  ReturnRejectReason,
  UndoAction,
  UndoKind,
  UndoQueue,
  UndoStage,
  UndoStockState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { type ViewUndo, mapUndo } from "@fe-platform/contract/views/undos";
import { UndoCard } from "@fe-platform/ui/adapters/UndoCard";
import { violations } from "@fe-platform/ui/testing/axe";

import {
  closeCashClaimAction,
  decideReturnAction,
} from "@/features/orders/actions";
import type { UndoWorkRow } from "@/lib/gateway/undos";

import { UndoControls } from "./UndoControls";
import { UndoWorkView } from "./UndoWorkView";
import {
  closeDisputeHoldAction,
  findDisputeOfHoldAction,
  quoteUndoAction,
  retryUndoBookingAction,
} from "./actions";

vi.mock("./actions", () => ({
  retryUndoBookingAction: vi.fn(),
  quoteUndoAction: vi.fn(),
  findDisputeOfHoldAction: vi.fn(),
  closeDisputeHoldAction: vi.fn(),
}));
vi.mock("@/features/orders/actions", () => ({
  decideReturnAction: vi.fn(),
  closeCashClaimAction: vi.fn(),
}));
vi.mock("next/navigation", () => ({
  unstable_rethrow: () => {},
  useRouter: () => ({ refresh: vi.fn() }),
}));
const toastError = vi.fn();
const toastSuccess = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: toastError }),
}));

beforeEach(() => vi.clearAllMocks());
afterEach(cleanup);

const ago = (ms: number) => new Date(Date.now() - ms).toISOString();
const DAY = 24 * 60 * 60 * 1000;

const undo = (over: Partial<ViewUndo> = {}): ViewUndo => ({
  ...mapUndo(new OrderUndo()),
  key: "u-1",
  undoId: "u-1",
  returnId: "r-1",
  orderId: "o-1",
  kind: UndoKind.RETURN,
  stage: UndoStage.REFUND_REFUSED,
  money: 75290,
  actions: [UndoAction.RETRY_BOOKING],
  ...over,
});

const item = (
  over: Partial<ViewUndo> = {},
  since = ago(3 * DAY),
  late = true,
): UndoWorkRow => ({ undo: undo(over), since, late });

const counts = [
  { queue: UndoQueue.WAITING_SELLER, count: 1000, oldestSince: ago(9 * DAY) },
  { queue: UndoQueue.REFUSED, count: 3, oldestSince: ago(3 * DAY) },
  { queue: UndoQueue.STUCK, count: 0, oldestSince: "" },
];

const view = (
  over: Partial<React.ComponentProps<typeof UndoWorkView>> = {},
) => (
  <UndoWorkView
    counts={counts}
    queue={UndoQueue.REFUSED}
    items={[item()]}
    cursor=""
    nextCursor=""
    canDecide
    canRetry
    canCloseHold
    linkOrder
    {...over}
  />
);

const buttons = (orderId: string) =>
  within(screen.getByRole("row", { name: new RegExp(orderId) }))
    .queryAllByRole("button")
    .map((b) => b.textContent);

const RETRY = "Ghi sổ lại";

describe("UndoWorkView", () => {
  it("names the order in short and writes one form of time", () => {
    const id = "5d04c1f7-86c5-45d3-8d24-593d95478cb0";
    const name = `#${id.slice(0, 8)}`;
    const items = [item({ orderId: id }, "2026-11-02T17:00:00Z")];
    const { rerender } = render(view({ items }));
    const link = screen.getByRole("link", { name });
    expect(link).toHaveAttribute("title", id);
    expect(link.getAttribute("href")).toContain(id);
    expect(screen.getByText("00:00:00 3/11/2026")).toBeInTheDocument();
    rerender(view({ items, linkOrder: false }));
    expect(screen.getByText(name)).toHaveAttribute("title", id);
  });

  it("shows queues with count and age", async () => {
    const { container, rerender } = render(
      view({
        items: [
          item(),
          item(
            { key: "u-2", undoId: "u-2", orderId: "o-2", actions: [] },
            ago(2 * 60 * 60 * 1000),
            false,
          ),
        ],
      }),
    );
    for (const [name, href] of [
      [
        "Chờ người bán trả lời (1000+, lâu nhất 9 ngày)",
        "/admin/undos?queue=waiting_seller",
      ],
      ["Bị từ chối ghi sổ (3, lâu nhất 3 ngày)", "/admin/undos?queue=refused"],
      ["Chuyển tiền thất bại (0)", "/admin/undos?queue=stuck"],
    ]) {
      expect(screen.getByRole("link", { name })).toHaveAttribute("href", href);
    }
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows[0]).toHaveTextContent("o-1");
    expect(rows[0]).toHaveTextContent("3 ngày");
    expect(rows[0]).toHaveTextContent("Quá hạn");
    expect(rows[0]).toHaveTextContent("75.290đ");
    expect(rows[0]).toHaveTextContent("Thanh toán từ chối ghi sổ");
    expect(rows[1]).toHaveTextContent("2 giờ");
    expect(rows[1]).not.toHaveTextContent("Quá hạn");
    expect(screen.getByRole("link", { name: "#o-1" })).toHaveAttribute(
      "href",
      "/admin/orders/o-1",
    );
    expect(await violations(container)).toEqual([]);

    rerender(
      view({
        counts: [{ queue: UndoQueue.REFUSED, count: 0, oldestSince: "" }],
        items: [],
      }),
    );
    expect(screen.getByText("Không có việc nào đang chờ.")).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
    expect(await violations(container)).toEqual([]);
  });

  it("does not call all work done for one empty list", () => {
    const { rerender } = render(view({ items: [], cursor: "c1" }));
    const text = "Không có việc nào trong danh sách này.";
    expect(screen.getByText(text)).toBeInTheDocument();
    expect(screen.queryByText("Không có việc nào đang chờ.")).toBeNull();
    rerender(view({ items: [], queue: UndoQueue.STUCK }));
    expect(screen.getByText(text)).toBeInTheDocument();
  });

  it("links a stuck transfer to the refunds of its order", () => {
    render(
      view({
        queue: UndoQueue.STUCK,
        counts: [{ queue: UndoQueue.STUCK, count: 1, oldestSince: "" }],
        items: [item({ stage: UndoStage.MONEY_STUCK, actions: [] })],
      }),
    );
    expect(
      screen.getByRole("link", { name: "Xem khoản chuyển" }),
    ).toHaveAttribute("href", "/admin/payouts/refunds?order=o-1");
  });

  it("asks payment again once", async () => {
    let answer: (v: { ok: false; error: string }) => void = () => {};
    vi.mocked(retryUndoBookingAction).mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const user = userEvent.setup();
    render(view());
    await user.click(screen.getByRole("button", { name: RETRY }));
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveTextContent(
      "Gửi lại khoản hoàn này sang thanh toán. Không có gì được ghi hai lần.",
    );
    expect(await violations(document.body)).toEqual([]);
    const confirm = within(dialog).getByRole("button", {
      name: "Xác nhận ghi sổ lại",
    });
    await user.dblClick(confirm);
    expect(retryUndoBookingAction).toHaveBeenCalledTimes(1);
    expect(retryUndoBookingAction).toHaveBeenCalledWith("u-1");
    answer({ ok: false, error: "Không gửi lại được khoản hoàn này." });
    await waitFor(() =>
      expect(dialog).toHaveTextContent("Không gửi lại được khoản hoàn này."),
    );
  });

  it("says that payment was asked again", async () => {
    vi.mocked(retryUndoBookingAction).mockResolvedValue({
      ok: true,
      data: { message: "Đã gửi lại khoản hoàn sang thanh toán." },
    });
    const user = userEvent.setup();
    render(view());
    await user.click(screen.getByRole("button", { name: RETRY }));
    await user.click(
      screen.getByRole("button", { name: "Xác nhận ghi sổ lại" }),
    );
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Đã gửi lại khoản hoàn sang thanh toán.",
      ),
    );
  });

  it("offers nothing for an unknown stage", () => {
    render(
      view({
        items: [
          item({
            stage: 99 as UndoStage,
            actions: [UndoAction.CLOSE_CASH, UndoAction.RETRY_BOOKING],
          }),
        ],
      }),
    );
    expect(buttons("o-1")).toEqual([]);
  });

  it("a claim without an amount can still be rejected", async () => {
    vi.mocked(decideReturnAction).mockResolvedValue({
      ok: true,
      data: { message: "Đã từ chối yêu cầu." },
    });
    const user = userEvent.setup();
    const { container } = render(
      view({
        queue: UndoQueue.WAITING_SELLER,
        items: [
          item({
            key: "r-1",
            undoId: "",
            stage: UndoStage.RETURN_WAITING_SELLER,
            money: 0,
            estimated: true,
            partsUnknown: true,
            actions: [UndoAction.REJECT],
          }),
        ],
      }),
    );
    const row = screen.getByRole("row", { name: /o-1/ });
    expect(row).toHaveTextContent("Chưa tính được số tiền hoàn.");
    expect(row).not.toHaveTextContent("0đ");
    expect(buttons("o-1")).toEqual(["Từ chối"]);
    expect(await violations(container)).toEqual([]);

    await user.click(screen.getByTestId("undo-action-reject"));
    const dialog = screen.getByRole("dialog");
    const confirm = within(dialog).getByRole("button", {
      name: "Xác nhận từ chối",
    });
    expect(confirm).toBeDisabled();
    expect(decideReturnAction).not.toHaveBeenCalled();
    expect(await violations(document.body)).toEqual([]);
    await user.selectOptions(
      within(dialog).getByLabelText(/Lý do từ chối/),
      String(ReturnRejectReason.GOODS_USED),
    );
    await user.click(confirm);
    await waitFor(() =>
      expect(decideReturnAction).toHaveBeenCalledWith(
        "r-1",
        "reject",
        ReturnRejectReason.GOODS_USED,
      ),
    );
  });

  it("keeps the text of a refused act when its row goes", async () => {
    const REFUSED = "Trạng thái hiện tại không cho phép thao tác này.";
    const acts = [
      {
        action: UndoAction.APPROVE,
        call: decideReturnAction,
        open: "undo-action-approve",
        confirm: "Xác nhận duyệt",
      },
      {
        action: UndoAction.RETRY_BOOKING,
        call: retryUndoBookingAction,
        open: "undo-action-retry-booking",
        confirm: "Xác nhận ghi sổ lại",
      },
      {
        action: UndoAction.REJECT,
        call: decideReturnAction,
        open: "undo-action-reject",
        confirm: "Xác nhận từ chối",
      },
      {
        action: UndoAction.REFUND_NOW,
        call: decideReturnAction,
        open: "undo-action-refund-now",
        confirm: "Xác nhận hoàn tiền",
      },
      {
        action: UndoAction.CLOSE_CASH,
        call: closeCashClaimAction,
        open: "undo-action-close-cash",
        confirm: "Xác nhận",
      },
      {
        action: UndoAction.CLOSE_DISPUTE_HOLD,
        call: closeDisputeHoldAction,
        open: "undo-action-close-hold",
        confirm: "Xác nhận",
      },
    ];
    vi.mocked(findDisputeOfHoldAction).mockResolvedValue({ status: "none" });
    vi.mocked(quoteUndoAction).mockResolvedValue({
      status: "ok",
      quote: { money: 1000, xu: 0, channel: UndoChannel.UNSPECIFIED } as never,
    });
    for (const act of acts) {
      toastError.mockClear();
      let answer: (v: { ok: false; error: string }) => void = () => {};
      vi.mocked(act.call).mockReturnValue(
        new Promise((resolve) => {
          answer = resolve;
        }),
      );
      const user = userEvent.setup();
      const { rerender, unmount } = render(
        view({ items: [item({ actions: [act.action] })] }),
      );
      await user.click(screen.getByTestId(act.open));
      const dialog = screen.getByRole("dialog");
      if (act.action === UndoAction.REJECT) {
        await user.selectOptions(
          within(dialog).getByLabelText(/Lý do từ chối/),
          String(ReturnRejectReason.GOODS_USED),
        );
      }
      if (
        act.action === UndoAction.CLOSE_CASH ||
        act.action === UndoAction.CLOSE_DISPUTE_HOLD
      ) {
        await user.selectOptions(
          await within(dialog).findByRole("combobox"),
          String(CaseCloseReason.AGREED),
        );
      }
      const confirm = within(dialog).getByRole("button", {
        name: act.confirm,
      });
      await waitFor(() => expect(confirm).toBeEnabled());
      await user.click(confirm);
      rerender(view({ items: [] }));
      answer({ ok: false, error: REFUSED });
      await waitFor(() => expect(toastError).toHaveBeenCalledWith(REFUSED));
      unmount();
    }
  });

  it.each([
    [false, 0, "Voucher đã trả hết tiền hàng nên không có tiền hoàn lại."],
    [true, 0, "Voucher đã trả hết tiền hàng nên không có tiền hoàn lại."],
    [
      false,
      50000,
      "Giá trị của đơn đã nằm trong khoản hoàn khác nên yêu cầu này không có thêm tiền.",
    ],
    [
      true,
      50000,
      "Giá trị của đơn đã nằm trong khoản hoàn khác nên yêu cầu này không có thêm tiền.",
    ],
  ])(
    "says that a claim worth nothing gives no money: cash %s, asked %s",
    async (cash, asked, sentence) => {
      vi.mocked(quoteUndoAction).mockResolvedValue({
        status: "ok",
        quote: {
          asked,
          money: 0,
          xu: 0,
          channel: cash ? UndoChannel.SELLER_CASH : UndoChannel.UNSPECIFIED,
        } as never,
      });
      render(view({ items: [item({ actions: [UndoAction.REFUND_NOW] })] }));
      await userEvent
        .setup()
        .click(screen.getByTestId("undo-action-refund-now"));
      const dialog = screen.getByRole("dialog");
      await waitFor(() => expect(dialog).toHaveTextContent(sentence));
      expect(dialog).not.toHaveTextContent("0đ");
      expect(dialog).not.toHaveTextContent("Ví của người bán");
      expect(dialog).not.toHaveTextContent("tiền mặt");
    },
  );

  it("names only the xu when a cash order gives no money", async () => {
    vi.mocked(quoteUndoAction).mockResolvedValue({
      status: "ok",
      quote: {
        asked: 5000,
        money: 0,
        xu: 5000,
        channel: UndoChannel.SELLER_CASH,
      } as never,
    });
    render(view({ items: [item({ actions: [UndoAction.REFUND_NOW] })] }));
    await userEvent.setup().click(screen.getByTestId("undo-action-refund-now"));
    const dialog = screen.getByRole("dialog");
    await waitFor(() =>
      expect(dialog).toHaveTextContent("Người mua nhận lại5.000 xu"),
    );
    expect(dialog).not.toHaveTextContent("tiền mặt");
  });

  it("colours a stage as the order page does", () => {
    for (const stage of [
      UndoStage.RETURN_WAITING_SELLER,
      UndoStage.MONEY_PAID,
      UndoStage.MONEY_STUCK,
    ]) {
      const card = render(
        <UndoCard
          undo={undo({ stage })}
          reader="staff"
          method={PaymentMethod.UNSPECIFIED}
        />,
      );
      const wanted = screen.getByTestId("undo-badge").className;
      card.unmount();
      const table = render(view({ items: [item({ stage })] }));
      expect(screen.getByTestId("undo-badge").className).toBe(wanted);
      table.unmount();
    }
  });

  it("draws a button only with the right of its call", () => {
    const items = [
      item({
        actions: [
          UndoAction.APPROVE,
          UndoAction.REJECT,
          UndoAction.RETRY_BOOKING,
        ],
      }),
    ];
    const { rerender } = render(view({ items, canRetry: false }));
    expect(buttons("o-1")).toEqual(["Duyệt", "Từ chối"]);
    rerender(view({ items, canDecide: false }));
    expect(buttons("o-1")).toEqual([RETRY]);
  });

  it("says that a failed queue was not read", () => {
    render(view({ items: [], error: "unavailable" }));
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Chưa tải được danh sách này.",
    );
    expect(screen.queryByText("Không có việc nào đang chờ.")).toBeNull();
    expect(
      screen.getByRole("link", {
        name: "Bị từ chối ghi sổ (3, lâu nhất 3 ngày)",
      }),
    ).toBeInTheDocument();
  });

  const line = (
    title: string,
    variantName: string,
    quantity: number,
    goodsValue = 0,
  ) => ({
    orderItemId: `${title}-${variantName}`,
    title,
    variantName,
    quantity,
    goodsValue,
    restock: null,
  });

  const claim = (over: Partial<ViewUndo> = {}): Partial<ViewUndo> => ({
    key: "r-1",
    undoId: "",
    stage: UndoStage.RETURN_WAITING_SELLER,
    returnKind: ReturnKind.GOODS,
    returnReason: ReturnReason.DEFECTIVE,
    money: 429000,
    shipping: 32000,
    estimated: true,
    actions: [UndoAction.APPROVE, UndoAction.REJECT],
    ...over,
  });

  const FEE = "Trong đó có 32.000đ phí vận chuyển.";
  const WITHOUT_GOODS =
    "Không gồm phí vận chuyển. Phí này chỉ được hoàn bằng hoàn tiền thiện chí. Người mua không thể gửi thêm yêu cầu trả hàng cho đơn này.";

  const cellOf = (orderId: string, column: string) => {
    const heads = screen.getAllByRole("columnheader").map((h) => h.textContent);
    const row = screen.getByRole("row", { name: new RegExp(orderId) });
    return within(row).getAllByRole("cell")[
      heads.indexOf(column)
    ] as HTMLElement;
  };

  it("shows what comes back", async () => {
    const { container } = render(
      view({
        items: [
          item(
            claim({
              orderId: "o-open",
              lines: [line("Áo thun", "Đỏ", 2), line("Quần", "", 1)],
            }),
          ),
          item({
            key: "u-2",
            undoId: "u-2",
            orderId: "o-done",
            returnKind: ReturnKind.GOODS,
            lines: [line("Mũ", "Xanh", 1, 82396)],
          }),
          item(
            claim({
              key: "r-3",
              orderId: "o-money",
              returnKind: ReturnKind.REFUND_ONLY,
              shipping: 0,
            }),
          ),
          item({
            key: "u-4",
            undoId: "u-4",
            orderId: "o-will",
            kind: UndoKind.GOODWILL,
          }),
          item(
            claim({
              key: "r-5",
              orderId: "o-count",
              lines: [line("", "", 2)],
            }),
          ),
        ],
      }),
    );
    const open = cellOf("o-open", "Yêu cầu");
    expect(open).toHaveTextContent("Trả hàng");
    expect(open).toHaveTextContent("Áo thun (Đỏ) × 2");
    expect(open).toHaveTextContent("Quần × 1");
    expect(open).not.toHaveTextContent("đ");
    expect(cellOf("o-done", "Yêu cầu")).toHaveTextContent(
      "Mũ (Xanh) × 1: 82.396đ",
    );
    expect(cellOf("o-money", "Yêu cầu").textContent).toBe(
      "Hoàn tiền, không trả hàng",
    );
    expect(cellOf("o-will", "Yêu cầu").textContent).toBe("Hoàn tiền thiện chí");
    expect(cellOf("o-count", "Yêu cầu")).toHaveTextContent("2 sản phẩm");
    expect(await violations(container)).toEqual([]);
  });

  it("names the claim and the fee at every width", () => {
    render(
      view({
        items: [
          item(
            claim({ lines: [line("Mũ", "", 1)], returnNote: "Rách một bên" }),
          ),
        ],
      }),
    );
    expect(cellOf("o-1", "Lý do").textContent).toBe(
      "sản phẩm bị lỗiRách một bên",
    );
    expect(cellOf("o-1", "Lý do").className).not.toContain("hidden");
    expect(
      screen.getByRole("columnheader", { name: "Lý do" }).className,
    ).not.toContain("hidden");
    const cell = cellOf("o-1", "Yêu cầu");
    expect(cell).toHaveTextContent("Mũ × 1");
    expect(cell.className).not.toContain("hidden");
    expect(
      screen.getByRole("columnheader", { name: "Yêu cầu" }).className,
    ).not.toContain("hidden");
    expect(cellOf("o-1", "Hoàn")).toHaveTextContent("429.000đ");
    expect(cellOf("o-1", "Hoàn")).toHaveTextContent(FEE);
    expect(screen.getAllByText(FEE)).toHaveLength(1);
    expect(buttons("o-1")).toEqual(["Duyệt", "Từ chối"]);
  });

  it("keeps the fee against the total with the amount", () => {
    const fee = "Trong tổng tiền hoàn 82.396đ có 32.000đ phí vận chuyển.";
    render(
      view({
        items: [item(claim({ orderId: "o-1", money: 20000, xu: 62396 }))],
      }),
    );
    expect(cellOf("o-1", "Hoàn")).toHaveTextContent(fee);
    expect(screen.getAllByText(fee)).toHaveLength(1);
  });

  it("says what a claim without goods excludes", () => {
    render(
      view({
        items: [
          item(claim({ returnKind: ReturnKind.REFUND_ONLY, shipping: 0 })),
        ],
      }),
    );
    expect(cellOf("o-1", "Hoàn")).toHaveTextContent(WITHOUT_GOODS);
    expect(screen.getAllByText(WITHOUT_GOODS)).toHaveLength(1);
  });

  it("calls a claim without goods a request", async () => {
    const REFUSED = "Trạng thái hiện tại không cho phép thao tác này.";
    vi.mocked(decideReturnAction).mockResolvedValue({
      ok: false,
      error: REFUSED,
    });
    const user = userEvent.setup();
    render(
      view({
        items: [
          item(claim({ returnKind: ReturnKind.REFUND_ONLY, shipping: 0 })),
        ],
      }),
    );
    for (const [testId, text, confirm] of [
      [
        "undo-action-approve",
        "Người mua được hoàn theo yêu cầu này.",
        "Xác nhận duyệt",
      ],
      [
        "undo-action-reject",
        "Yêu cầu bị từ chối. Người mua được biết lý do.",
        "Xác nhận từ chối",
      ],
    ] as const) {
      await user.click(screen.getByTestId(testId));
      const dialog = screen.getByRole("dialog");
      expect(dialog).toHaveTextContent(text);
      expect(dialog.textContent?.replace(text, "")).not.toMatch(/trả hàng/i);
      if (testId === "undo-action-reject") {
        await user.selectOptions(
          within(dialog).getByLabelText(/Lý do từ chối/),
          String(ReturnRejectReason.OTHER),
        );
      }
      const button = within(dialog).getByRole("button", { name: confirm });
      await waitFor(() => expect(button).toBeEnabled());
      await user.click(button);
      await waitFor(() => expect(dialog).toHaveTextContent(REFUSED));
      expect(dialog.textContent?.replace(text, "")).not.toMatch(/trả hàng/i);
      await user.keyboard("{Escape}");
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    }
  });

  it("draws no button for an action that staff do not have", () => {
    render(
      <UndoControls undo={undo()} actions={[UndoAction.RECORD_GOODS_BACK]} />,
    );
    expect(screen.queryAllByRole("button")).toEqual([]);
  });

  const held = (over: Partial<ViewUndo> = {}) =>
    item({
      stage: UndoStage.IN_DISPUTE,
      actions: [UndoAction.CLOSE_DISPUTE_HOLD],
      disputeId: "d-hold",
      disputeUnconfirmed: true,
      ...over,
    });

  it("links a dispute to its case and an unannounced one to none", async () => {
    const announced = (key: string, disputeId: string) => ({
      key,
      undoId: key,
      orderId: `o-${key}`,
      disputeId,
      disputeUnconfirmed: false,
      actions: [],
    });
    const { container } = render(
      view({
        queue: UndoQueue.IN_DISPUTE,
        counts: [{ queue: UndoQueue.IN_DISPUTE, count: 3, oldestSince: "" }],
        items: [
          { ...held(announced("a", "d-1")), since: ago(6 * DAY) },
          {
            ...held(announced("b", "d 2")),
            since: ago(2 * 60 * 60 * 1000),
            late: false,
          },
          held({ orderId: "o-c" }),
        ],
      }),
    );
    const rows = screen.getAllByRole("row").slice(1);
    const link = (row: HTMLElement) =>
      within(row).queryByRole("link", { name: "Xem khiếu nại" });
    expect(rows[0]).toHaveTextContent("6 ngày");
    expect(rows[0]).toHaveTextContent("Quá hạn");
    expect(link(rows[0])).toHaveAttribute(
      "href",
      "/admin/disputes?dispute=d-1",
    );
    expect(link(rows[1])).toHaveAttribute(
      "href",
      "/admin/disputes?dispute=d%202",
    );
    expect(link(rows[2])).toBeNull();
    expect(rows[2]).toHaveTextContent(
      "Đã giữ tiền nhưng chưa nhận được thông báo về khiếu nại.",
    );
    expect(await violations(container)).toEqual([]);
  });

  it("looks for a dispute before a hold is closed", async () => {
    let answer: (v: { status: "open"; disputeId: string }) => void = () => {};
    vi.mocked(findDisputeOfHoldAction).mockReturnValueOnce(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const user = userEvent.setup();
    render(view({ items: [held()] }));
    expect(findDisputeOfHoldAction).not.toHaveBeenCalled();
    const show = () => user.click(screen.getByTestId("undo-action-close-hold"));
    const confirm = () => screen.queryByRole("button", { name: "Xác nhận" });
    const cancel = () =>
      user.click(screen.getByRole("button", { name: "Hủy" }));

    await show();
    const dialog = screen.getByRole("dialog");
    expect(findDisputeOfHoldAction).toHaveBeenCalledWith("o-1", "r-1");
    expect(dialog).toHaveTextContent("Đang kiểm tra khiếu nại của đơn này.");
    expect(confirm()).toBeDisabled();
    expect(await violations(document.body)).toEqual([]);
    answer({ status: "open", disputeId: "d-9" });
    await waitFor(() =>
      expect(dialog).toHaveTextContent(
        "Khiếu nại này đã được lưu. Hãy xử lý khiếu nại thay vì đóng khoản giữ.",
      ),
    );
    expect(
      within(dialog).getByRole("link", { name: "Xem khiếu nại" }),
    ).toHaveAttribute("href", "/admin/disputes?dispute=d-9");
    expect(confirm()).toBeDisabled();
    expect(await violations(document.body)).toEqual([]);
    await cancel();

    vi.mocked(findDisputeOfHoldAction).mockResolvedValueOnce({
      status: "none",
    });
    await show();
    expect(await screen.findByLabelText(/^Ghi chú/)).toBeInTheDocument();
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Chưa thấy khiếu nại nào đang mở cho yêu cầu này. Tiền của người bán không còn bị giữ vì khoản này, và người mua có lại thời gian khiếu nại còn dư.",
    );
    expect(confirm()).toBeDisabled();
    await user.selectOptions(
      screen.getByRole("combobox"),
      String(CaseCloseReason.AGREED),
    );
    expect(confirm()).toBeEnabled();
    expect(await violations(document.body)).toEqual([]);
    await cancel();

    vi.mocked(findDisputeOfHoldAction)
      .mockRejectedValueOnce(new Error("lost"))
      .mockResolvedValueOnce({ status: "none" });
    await show();
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Chưa kiểm tra được khiếu nại. Hãy thử lại.",
      ),
    );
    expect(confirm()).toBeDisabled();
    expect(await violations(document.body)).toEqual([]);
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await screen.findByLabelText(/^Ghi chú/)).toBeInTheDocument();
    expect(closeDisputeHoldAction).not.toHaveBeenCalled();
  });

  it("reads the dispute again after a refused close", async () => {
    const STORED =
      "Khiếu nại này đã được lưu. Hãy xử lý khiếu nại thay vì đóng khoản giữ.";
    const UNCHECKED = "Chưa kiểm tra được khiếu nại. Hãy thử lại.";
    for (const [error, second] of [
      [STORED, { status: "open", disputeId: "d-9" }],
      [UNCHECKED, { status: "unknown" }],
    ] as const) {
      vi.mocked(findDisputeOfHoldAction)
        .mockResolvedValueOnce({ status: "none" })
        .mockResolvedValueOnce(second);
      vi.mocked(closeDisputeHoldAction).mockResolvedValueOnce({
        ok: false,
        error,
      });
      const user = userEvent.setup();
      const { unmount } = render(view({ items: [held()] }));
      await user.click(screen.getByTestId("undo-action-close-hold"));
      await user.selectOptions(
        await screen.findByRole("combobox"),
        String(CaseCloseReason.AGREED),
      );
      await user.click(screen.getByRole("button", { name: "Xác nhận" }));
      const dialog = screen.getByRole("dialog");
      await waitFor(() =>
        expect(screen.getByRole("button", { name: "Xác nhận" })).toBeDisabled(),
      );
      await waitFor(() => expect(dialog).toHaveTextContent(error));
      expect(within(dialog).getAllByText(error)).toHaveLength(1);
      expect(dialog).not.toHaveTextContent("Chưa thấy khiếu nại nào đang mở");
      expect(
        within(dialog)
          .queryByRole("link", { name: "Xem khiếu nại" })
          ?.getAttribute("href") ?? null,
      ).toBe(second.status === "open" ? "/admin/disputes?dispute=d-9" : null);
      expect(toastError).toHaveBeenCalledWith(error);
      unmount();
    }
  });

  it("closes a hold once with its note", async () => {
    vi.mocked(findDisputeOfHoldAction).mockResolvedValue({ status: "none" });
    let answer: (v: { ok: true; data: { message: string } }) => void = () => {};
    vi.mocked(closeDisputeHoldAction).mockReturnValue(
      new Promise((resolve) => {
        answer = resolve;
      }),
    );
    const user = userEvent.setup();
    render(view({ items: [held()] }));
    await user.click(screen.getByTestId("undo-action-close-hold"));
    const note = await screen.findByLabelText(/^Ghi chú/);
    const confirm = screen.getByRole("button", { name: "Xác nhận" });
    await user.selectOptions(
      screen.getByRole("combobox"),
      String(CaseCloseReason.OTHER),
    );
    await user.type(note, "  ");
    expect(confirm).toBeDisabled();
    expect(closeDisputeHoldAction).not.toHaveBeenCalled();
    fireEvent.change(note, { target: { value: " lost event " } });
    await user.dblClick(confirm);
    expect(closeDisputeHoldAction).toHaveBeenCalledTimes(1);
    expect(closeDisputeHoldAction).toHaveBeenCalledWith(
      "o-1",
      "r-1",
      CaseCloseReason.OTHER,
      " lost event ",
    );
    answer({ ok: true, data: { message: "Đã đóng khoản giữ." } });
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith("Đã đóng khoản giữ."),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
