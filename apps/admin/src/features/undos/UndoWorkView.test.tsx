import {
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
  ReturnRejectReason,
  UndoAction,
  UndoKind,
  UndoQueue,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { type ViewUndo, mapUndo } from "@fe-platform/contract/views/undos";
import { violations } from "@fe-platform/ui/testing/axe";

import { decideReturnAction } from "@/features/orders/actions";
import type { UndoWorkRow } from "@/lib/gateway/undos";

import { UndoWorkView } from "./UndoWorkView";
import { retryUndoBookingAction } from "./actions";

vi.mock("./actions", () => ({
  retryUndoBookingAction: vi.fn(),
  quoteUndoAction: vi.fn(),
}));
vi.mock("@/features/orders/actions", () => ({
  decideReturnAction: vi.fn(),
  closeCashClaimAction: vi.fn(),
}));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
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
    expect(screen.getByRole("link", { name: "o-1" })).toHaveAttribute(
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

  it("a claim without an amount can still be rejected", async () => {
    vi.mocked(decideReturnAction).mockResolvedValue({
      ok: true,
      data: { message: "Đã từ chối trả hàng." },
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
    await user.click(confirm);
    expect(dialog).toHaveTextContent("Vui lòng chọn lý do từ chối.");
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
});
