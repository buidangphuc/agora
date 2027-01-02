import { setupUser } from "@/test/user";
import {
  CancelReason,
  OrderStatus,
  ReturnKind,
  UndoChannel,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { buyerCancelText } from "@fe-platform/contract/views/cancelReasons";
import { components } from "@fe-platform/tokens";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, waitFor, within } from "@testing-library/react";
import React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { OrderDetailView } from "./OrderDetailView";
import { cancelOrderAction } from "./actions";
import { orderSteps } from "./domain/orderDetail";
import { makeOrder, makeUndo, makeUndoList } from "./domain/orderFixtures";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh: vi.fn() }),
}));
vi.mock("./undoActions", () => ({
  quoteUndoAction: vi.fn(async () => ({
    status: "ok",
    quote: {
      asked: 120000,
      money: 120000,
      xu: 0,
      goods: 100000,
      shipping: 20000,
      channel: 1,
      goodsLeft: 100000,
      shippingLeft: 20000,
    },
  })),
}));
vi.mock("./actions", () => ({
  reorderAction: vi.fn(),
  cancelOrderAction: vi.fn(),
  createReturnRequestAction: vi.fn(),
  confirmReceiptAction: vi.fn(),
}));
vi.mock("@/features/review/ReviewModal", () => ({ ReviewModal: () => null }));
const DELIVERED = "2026-10-16T00:00:00.000Z";
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const CANCEL = makeUndoList([], { canCancel: true });
const RETURN = makeUndoList([], { canRequestReturn: true });

function view(
  order = makeOrder("order-1234-abcd"),
  undos: React.ComponentProps<typeof OrderDetailView>["undos"] = makeUndoList(),
) {
  return (
    <OrderDetailView
      order={order}
      undos={undos}
      timeline={<div data-testid="timeline-slot">timeline</div>}
    />
  );
}

beforeEach(() => vi.clearAllMocks());

describe("OrderDetailView", () => {
  it("says that a free order is being confirmed until it is paid", () => {
    const free = (status: OrderStatus) =>
      makeOrder("order-1234-abcd", status, {
        paymentMethod: PaymentMethod.NOT_NEEDED,
        totalAmount: 0,
        xuAmount: 90000,
        orderValue: 90000,
      });
    const { rerender } = render(view(free(OrderStatus.PENDING)));
    expect(screen.getByText("Đang xác nhận đơn")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Thanh toán lại" })).toBeNull();
    expect(screen.getByText("Đã dùng xu")).toBeInTheDocument();
    expect(screen.getByText("-90.000 xu")).toBeInTheDocument();
    rerender(view(free(OrderStatus.PAID)));
    expect(screen.queryByText("Đang xác nhận đơn")).toBeNull();
  });

  it("shows header, progress, descriptions, items and tabs for a shipped order", () => {
    render(
      view(
        makeOrder("order-1234-abcd", OrderStatus.SHIPPED, {
          trackingNumber: "TRK9",
          voucherCode: "SALE10",
          discountAmount: 5000,
        }),
      ),
    );
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Mã đơn: #order-12",
    );
    expect(
      screen.getByRole("navigation", { name: "Breadcrumb" }),
    ).toHaveTextContent("Đơn hàng của tôi");
    expect(screen.getByTestId("order-status")).toHaveTextContent(
      "Đang giao hàng",
    );

    const current = screen
      .getAllByText("Đang vận chuyển")
      .map((el) => el.closest("[aria-current='step']"))
      .filter(Boolean);
    expect(current.length).toBeGreaterThan(0);

    expect(screen.getByText("Người nhận")).toBeInTheDocument();
    expect(screen.getByText("SALE10")).toBeInTheDocument();
    expect(screen.getByText("TRK9")).toBeInTheDocument();
    expect(screen.getByRole("table")).toBeInTheDocument();
    expect(screen.getByText("Áo thun")).toBeInTheDocument();
    expect(screen.getByText("Giảm giá")).toBeInTheDocument();
    expect(screen.getByRole("tab", { name: "Hành trình" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
    expect(screen.getByTestId("timeline-slot")).toBeInTheDocument();
  });

  it("keeps the items table inside its own horizontal scroller at 375px", () => {
    render(view());
    expect(screen.getByRole("region", { name: "Sản phẩm" })).toHaveClass(
      "min-w-0",
    );
    expect(screen.getByRole("table").parentElement).toHaveClass(
      "overflow-x-auto",
    );
  });

  it("hides voucher, tracking and discount rows when there is no data", () => {
    render(view());
    expect(screen.queryByText("Mã giảm giá")).toBeNull();
    expect(screen.queryByText("Mã vận đơn")).toBeNull();
    expect(screen.queryByText("Giảm giá")).toBeNull();
  });

  it("offers Mua lại and Hủy đơn but not a return on a pending order", () => {
    render(view(undefined, CANCEL));
    expect(screen.getByRole("button", { name: "Mua lại" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Hủy đơn" })).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toBeNull();
  });

  it("offers a return and review, but no cancel, on a completed order", () => {
    render(view(makeOrder("o1", OrderStatus.COMPLETED), RETURN));
    expect(
      screen.getAllByRole("button", { name: "Yêu cầu trả hàng" }).length,
    ).toBeGreaterThan(0);
    expect(
      screen.getByRole("button", { name: "Đánh giá" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Hủy đơn" })).toBeNull();
  });

  it("offers a return as the answer says", () => {
    const rejected = makeUndo({ stage: UndoStage.RETURN_REJECTED });
    for (const status of [
      OrderStatus.SHIPPED,
      OrderStatus.COMPLETED,
      OrderStatus.CANCELLED,
    ]) {
      for (const canRequestReturn of [true, false]) {
        const { unmount } = render(
          view(
            makeOrder("o1", status, { deliveredAt: DELIVERED }),
            makeUndoList([rejected], { canRequestReturn }),
          ),
        );
        expect(
          screen.queryAllByRole("button", {
            name: "Yêu cầu trả hàng",
            hidden: true,
          }),
          `${status} ${canRequestReturn}`,
        ).toHaveLength(canRequestReturn ? 1 : 0);
        unmount();
      }
    }
  });

  it("a completed order reads Đã hoàn thành", () => {
    render(view(makeOrder("o1", OrderStatus.COMPLETED)));
    expect(screen.getByTestId("order-status")).toHaveTextContent(
      "Đã hoàn thành",
    );
  });

  it("shows the breadcrumb link, the recipient and the payment figures", () => {
    render(
      view(
        makeOrder("order-1234-abcd", OrderStatus.SHIPPED, {
          recipientName: "Nguyen Van A",
        }),
      ),
    );
    expect(
      within(screen.getByRole("navigation", { name: "Breadcrumb" })).getByRole(
        "link",
        { name: "Đơn hàng của tôi" },
      ),
    ).toHaveAttribute("href", "/account/orders");
    const value = (label: string) =>
      screen.getByText(label, { selector: "dt" }).nextElementSibling;
    expect(value("Người nhận")).toHaveTextContent("Nguyen Van A");
    expect(value("Hình thức thanh toán")).toHaveTextContent(
      "Thanh toán khi nhận hàng",
    );
    expect(value("Tổng tiền hàng")).toHaveTextContent("100.000");
    expect(value("Phí vận chuyển")).toHaveTextContent("20.000");
    expect(value("Tổng thanh toán")).toHaveTextContent("120.000");
  });

  it("puts the id, the info badge and the total in the header, the current step in the progress and the item in the table", () => {
    render(view(makeOrder("order-1234-abcd", OrderStatus.SHIPPED)));
    const header = screen
      .getByRole("heading", { level: 1 })
      .closest("header") as HTMLElement;
    expect(screen.getByRole("heading", { level: 1 })).toHaveClass(
      ...components.pageHeader.title.buyer.split(" "),
    );
    expect(within(header).getByText("120.000đ")).toBeInTheDocument();
    expect(within(header).getByTestId("order-status")).toHaveClass(
      ...components.tone.info.split(" "),
    );
    expect(
      within(header).getByRole("navigation", { name: "Breadcrumb" }),
    ).toHaveTextContent("Chi tiết #order-12");
    const progress = screen.getAllByRole("navigation", { name: "Progress" });
    expect(progress.length).toBeGreaterThan(0);
    for (const nav of progress) {
      expect(nav.querySelector('[aria-current="step"]')).toHaveTextContent(
        "Đang vận chuyển",
      );
    }
    expect(
      within(screen.getByRole("table")).getByText("Áo thun"),
    ).toBeInTheDocument();
  });

  it("replaces the Stepper by an Alert on a cancelled order", () => {
    render(view(makeOrder("o1", OrderStatus.CANCELLED)));
    expect(screen.getByText("Đơn hàng đã hủy")).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Progress" })).toBeNull();
    expect(screen.queryByRole("button", { name: "Hủy đơn" })).toBeNull();
  });

  it("a cancelled order says where the money is", () => {
    const cancel = (over: Parameters<typeof makeUndo>[0]) =>
      makeUndo({
        kind: UndoKind.CANCEL,
        returnId: "",
        key: "u1",
        undoId: "u1",
        cancelReason: CancelReason.ADMIN_FORCE_FAIL,
        asked: 0,
        ...over,
      });
    const cases: [ReturnType<typeof makeUndo>, PaymentMethod, string[]][] = [
      [
        cancel({ stage: UndoStage.MONEY_ON_THE_WAY, money: 120000 }),
        PaymentMethod.MOCK_MOMO,
        ["120.000đ đang được chuyển về ví điện tử của bạn."],
      ],
      [
        cancel({
          stage: UndoStage.CANCELLED_NOT_COLLECTED,
          channel: UndoChannel.NONE,
          money: 0,
          xu: 5000,
        }),
        PaymentMethod.COD,
        ["Bạn chưa bị thu tiền.", "5.000 xu sẽ về tài khoản xu của bạn."],
      ],
      [
        cancel({ stage: UndoStage.CANCELLED_ALREADY_REFUNDED, money: 0 }),
        PaymentMethod.MOCK_MOMO,
        ["Mọi khoản của đơn đã được chấp nhận hoàn trước đó."],
      ],
      [
        cancel({
          stage: UndoStage.CANCELLED_NOT_COLLECTED,
          channel: UndoChannel.NONE,
          money: 0,
        }),
        PaymentMethod.MOCK_MOMO,
        ["Agora chưa nhận được thanh toán. Nếu bạn đã trả tiền"],
      ],
    ];
    for (const [undo, paymentMethod, texts] of cases) {
      const { unmount } = render(
        view(
          makeOrder("o1", OrderStatus.CANCELLED, {
            cancelReason: CancelReason.ADMIN_FORCE_FAIL,
            paymentMethod,
          }),
          makeUndoList([undo]),
        ),
      );
      const alert = within(
        screen.getByRole("region", { name: "Tiến trình đơn hàng" }),
      );
      const note = buyerCancelText(CancelReason.ADMIN_FORCE_FAIL, "vi");
      expect(alert.getByText(note)).toBeInTheDocument();
      const region = screen.getByRole("region", {
        name: "Tiến trình đơn hàng",
      });
      for (const text of texts) expect(region).toHaveTextContent(text);
      expect(region).not.toHaveTextContent("đã về");
      if (!texts[0].startsWith("Bạn chưa")) {
        expect(region).not.toHaveTextContent("chưa bị thu");
      }
      expect(
        alert.getByRole("link", { name: "Xem phần hoàn và trả" }),
      ).toHaveAttribute("href", "/account/orders/o1?tab=returns");
      unmount();
    }
  });

  it("cancel calls cancelOrderAction once and the badge follows the revalidated order", async () => {
    vi.mocked(cancelOrderAction).mockResolvedValue({ ok: true });
    const { rerender } = render(view(undefined, CANCEL));
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Hủy đơn" }));
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Xác nhận hủy đơn" }),
      ).toBeEnabled(),
    );
    await user.click(screen.getByRole("button", { name: "Xác nhận hủy đơn" }));

    await waitFor(() => expect(cancelOrderAction).toHaveBeenCalledTimes(1));
    expect(cancelOrderAction).toHaveBeenCalledWith(
      "order-1234-abcd",
      expect.any(String),
    );
    await waitFor(() => expect(toast.success).toHaveBeenCalled());
    // The page is re-rendered from revalidated server data.
    expect(screen.getByTestId("order-status")).toHaveTextContent("Chờ xử lý");
    rerender(view(makeOrder("order-1234-abcd", OrderStatus.CANCELLED)));
    expect(screen.getByTestId("order-status")).toHaveTextContent("Đã hủy");
  });

  it("returns tab shows Empty for an order without a return", () => {
    render(view(makeOrder("o1", OrderStatus.COMPLETED)));
    const panel = screen.getByTestId("return-section");
    expect(
      within(panel).getByText("Chưa có yêu cầu trả hàng hay hoàn tiền"),
    ).toBeInTheDocument();
  });
});

describe("OrderDetailView markup", () => {
  it("has no invalid DOM nesting (a hydration error in the browser)", () => {
    const error = vi.spyOn(console, "error").mockImplementation(() => {});
    render(
      view(makeOrder("o1", OrderStatus.COMPLETED, { discountAmount: 1000 })),
    );
    expect(error).not.toHaveBeenCalled();
    error.mockRestore();
  });
});

describe("orderSteps", () => {
  const statuses = (order: ReturnType<typeof makeOrder>) =>
    orderSteps(order).map((s) => s.status);
  const titles = (order: ReturnType<typeof makeOrder>) =>
    orderSteps(order).map((s) => s.title);

  it("marks steps before the current one complete", () => {
    expect(statuses(makeOrder("o1", OrderStatus.SHIPPED))).toEqual([
      "complete",
      "complete",
      "current",
      "upcoming",
      "upcoming",
    ]);
  });

  it("marks every step complete when the order is completed", () => {
    expect(
      statuses(makeOrder("o1", OrderStatus.COMPLETED)).every(
        (s) => s === "complete",
      ),
    ).toBe(true);
  });

  it("a cash order on the road is not paid", () => {
    const order = makeOrder("o1", OrderStatus.SHIPPED);
    expect(titles(order)).toEqual([
      "Đã đặt hàng",
      "Đóng gói",
      "Đang vận chuyển",
      "Đã giao",
      "Đã thanh toán",
    ]);
    expect(statuses(order)[4]).toBe("upcoming");
  });

  it("a delivered order is delivered before it is completed", () => {
    const online = makeOrder("o1", OrderStatus.SHIPPED, {
      paymentMethod: PaymentMethod.MOCK_MOMO,
      paidAt: "24/12/2026 09:00",
      deliveredAt: DELIVERED,
    });
    expect(titles(online)).toEqual([
      "Đã đặt hàng",
      "Đã thanh toán",
      "Đóng gói",
      "Đang vận chuyển",
      "Đã giao",
    ]);
    expect(statuses(online).every((s) => s === "complete")).toBe(true);
    const cash = makeOrder("o1", OrderStatus.SHIPPED, {
      deliveredAt: DELIVERED,
    });
    expect(statuses(cash).every((s) => s === "complete")).toBe(true);
  });
});

const NOW = new Date("2026-10-17T10:00:00.000Z");
const iso = (ms: number) => new Date(ms).toISOString();
const HOUR = 3_600_000;
const DAY = 24 * HOUR;

describe("OrderDetailView lifecycle", () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(NOW);
  });
  afterEach(() => vi.useRealTimers());

  it("Order lifecycle: cancel is offered only for pending and paid orders - cancel only for pending and paid", () => {
    for (const status of [
      OrderStatus.PENDING,
      OrderStatus.PAID,
      OrderStatus.SHIPPED,
    ]) {
      for (const canCancel of [true, false]) {
        const { unmount } = render(
          view(makeOrder("o1", status), makeUndoList([], { canCancel })),
        );
        expect(
          screen.queryAllByRole("button", { name: "Hủy đơn" }).length > 0,
          `status ${status} ${canCancel}`,
        ).toBe(canCancel);
        unmount();
      }
    }
  });

  it("a shipped order offers receipt and return only after delivery", () => {
    render(view(makeOrder("o1", OrderStatus.SHIPPED)));
    expect(
      screen.queryByRole("button", { name: "Đã nhận được hàng" }),
    ).toBeNull();
    expect(
      screen.queryAllByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toHaveLength(0);
  });

  it("the badge reads Đã giao after delivery", () => {
    render(
      view(makeOrder("o1", OrderStatus.SHIPPED, { deliveredAt: DELIVERED })),
    );
    expect(screen.getByTestId("order-status")).toHaveTextContent("Đã giao");
  });

  it("a lost parcel does not say that stock went back", () => {
    render(
      view(
        makeOrder("o1", OrderStatus.CANCELLED, {
          cancelReason: CancelReason.PARCEL_LOST,
        }),
      ),
    );
    expect(
      screen.getByText(buyerCancelText(CancelReason.PARCEL_LOST, "vi")),
    ).toBeInTheDocument();
    expect(screen.queryByText(/Tồn kho/)).toBeNull();
  });

  it("Order lifecycle: a shipped order offers receipt and return instead of cancel - shipped offers receipt and return", () => {
    render(
      view(
        makeOrder("o1", OrderStatus.SHIPPED, { deliveredAt: DELIVERED }),
        RETURN,
      ),
    );
    expect(screen.queryByRole("button", { name: "Hủy đơn" })).toBeNull();
    expect(
      screen.getAllByRole("button", { name: "Yêu cầu trả hàng" }).length,
    ).toBeGreaterThan(0);
    expect(
      screen.getAllByRole("button", { name: "Đã nhận được hàng" }).length,
    ).toBeGreaterThan(0);
  });

  it("Order lifecycle: an unpaid online order shows its deadline and the retry link - unpaid online order shows deadline and retry link", () => {
    render(
      view(
        makeOrder("order-1234-abcd", OrderStatus.PENDING, {
          paymentMethod: PaymentMethod.MOCK_MOMO,
          paymentDueAt: iso(NOW.getTime() + HOUR),
        }),
      ),
    );
    expect(screen.getByText(/Hạn thanh toán:.*2026/)).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Thanh toán lại" }),
    ).toHaveAttribute("href", "/checkout/pay/order-1234-abcd");
    expect(
      screen.queryByText(new RegExp(["Thanh toán", "ngay"].join(" "))),
    ).toBeNull();
  });

  it("Order lifecycle: a COD order shows no deadline and no pay action - cod order has no deadline or pay action", () => {
    render(view(makeOrder("o1", OrderStatus.PENDING)));
    expect(screen.queryByText(/Hạn thanh toán/)).toBeNull();
    expect(screen.queryByText(/Thanh toán lại/)).toBeNull();
    expect(screen.queryByText(/Đã hết hạn thanh toán/)).toBeNull();
  });

  it("Order lifecycle: the pay action disappears at the deadline instant - detail pay link becomes expiry text at the deadline", () => {
    const due = NOW.getTime() + HOUR;
    const order = makeOrder("o1", OrderStatus.PENDING, {
      paymentMethod: PaymentMethod.MOCK_MOMO,
      paymentDueAt: iso(due),
    });
    vi.setSystemTime(due - 1);
    const first = render(view(order));
    expect(
      screen.getByRole("link", { name: "Thanh toán lại" }),
    ).toBeInTheDocument();
    first.unmount();

    vi.setSystemTime(due);
    render(view(order));
    expect(screen.queryByRole("link", { name: "Thanh toán lại" })).toBeNull();
    expect(screen.getByText(/Đã hết hạn thanh toán/)).toBeInTheDocument();
  });

  it("Order lifecycle: an order with no deadline keeps its pay action - legacy order without deadline shows no deadline text", () => {
    render(
      view(
        makeOrder("o1", OrderStatus.PENDING, {
          paymentMethod: PaymentMethod.MOCK_MOMO,
          paymentDueAt: "",
        }),
      ),
    );
    expect(screen.queryByText(/Hạn thanh toán/)).toBeNull();
    expect(
      screen.getByRole("link", { name: "Thanh toán lại" }),
    ).toBeInTheDocument();
  });

  it("Order lifecycle: an expired order detail names the expiry - expired cancel names the expiry", () => {
    const expiredText =
      "Đơn hàng đã hết hạn thanh toán và được hệ thống hủy tự động.";
    const first = render(
      view(
        makeOrder("o1", OrderStatus.CANCELLED, {
          cancelReason: CancelReason.PAYMENT_EXPIRED,
        }),
      ),
    );
    expect(screen.getByText(expiredText)).toBeInTheDocument();
    first.unmount();

    render(
      view(
        makeOrder("o1", OrderStatus.CANCELLED, {
          cancelReason: CancelReason.CHANGED_MIND,
        }),
      ),
    );
    expect(screen.queryByText(expiredText)).toBeNull();
    expect(
      screen.getByText("Tồn kho sản phẩm đã được hoàn lại cho người bán."),
    ).toBeInTheDocument();
  });

  it("Seller ban: the order detail names a neutral reason - seller unavailable cancel", () => {
    const reason =
      "Người bán không thể giao đơn hàng này nên hệ thống đã hủy đơn.";
    const cancelled = (paidAt: string) =>
      view(
        makeOrder("o1", OrderStatus.CANCELLED, {
          cancelReason: CancelReason.SELLER_UNAVAILABLE,
          paidAt,
        }),
      );
    const first = render(cancelled("24/12/2026 09:00"));
    expect(screen.getByText(reason)).toBeInTheDocument();
    expect(screen.queryByText(/hoàn lại/)).toBeNull();
    first.unmount();

    render(cancelled(""));
    expect(screen.getByText(reason)).toBeInTheDocument();
    expect(screen.queryByText(/hoàn lại/)).toBeNull();
  });

  it("Order lifecycle: a shipped order states its automatic completion time - shipped shows the auto-complete time when set", () => {
    const first = render(
      view(
        makeOrder("o1", OrderStatus.SHIPPED, {
          autoCompleteAt: iso(NOW.getTime() + 7 * DAY),
        }),
      ),
    );
    expect(
      screen.getByText(/Tự động hoàn thành vào.*2026/),
    ).toBeInTheDocument();
    first.unmount();

    render(view(makeOrder("o1", OrderStatus.SHIPPED, { autoCompleteAt: "" })));
    expect(screen.queryByText(/Tự động hoàn thành vào/)).toBeNull();
  });

  it("Order lifecycle: a return is offered for shipped orders and inside the window - return action and window text inside the window", () => {
    render(
      view(
        makeOrder("o1", OrderStatus.COMPLETED, {
          returnWindowEndsAt: iso(NOW.getTime() + DAY),
        }),
        RETURN,
      ),
    );
    expect(
      screen.getAllByRole("button", { name: "Yêu cầu trả hàng" }).length,
    ).toBeGreaterThan(0);
    expect(
      screen.getByText(/Có thể gửi yêu cầu trả hàng \/ hoàn tiền đến.*2026/),
    ).toBeInTheDocument();
  });

  it("Order lifecycle: the return window closes at its end instant - window closed text replaces the return action", () => {
    const end = NOW.getTime() + DAY;
    const order = makeOrder("o1", OrderStatus.COMPLETED, {
      returnWindowEndsAt: iso(end),
    });
    vi.setSystemTime(end - 1);
    const first = render(view(order, RETURN));
    expect(screen.queryByText(/Đã hết thời hạn trả hàng/)).toBeNull();
    first.unmount();

    vi.setSystemTime(end);
    render(view(order));
    expect(screen.getByText(/Đã hết thời hạn trả hàng/)).toBeInTheDocument();
    expect(
      screen.queryAllByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toHaveLength(0);
  });

  it("Order lifecycle: a completed order without a window leaves the decision to the server - completed order without window shows no return deadline", () => {
    render(
      view(
        makeOrder("o1", OrderStatus.COMPLETED, { returnWindowEndsAt: "" }),
        RETURN,
      ),
    );
    expect(screen.queryByText(/Có thể gửi yêu cầu/)).toBeNull();
    expect(screen.queryByText(/Đã hết thời hạn trả hàng/)).toBeNull();
    expect(
      screen.getAllByRole("button", { name: "Yêu cầu trả hàng" }).length,
    ).toBeGreaterThan(0);
  });

  it.each([
    ["waits", ReturnKind.REFUND_ONLY, UndoStage.RETURN_WAITING_SELLER, true],
    ["is refunded", ReturnKind.REFUND_ONLY, UndoStage.UNDO_DONE, true],
    ["is in dispute", ReturnKind.REFUND_ONLY, UndoStage.IN_DISPUTE, true],
    ["is rejected", ReturnKind.REFUND_ONLY, UndoStage.RETURN_REJECTED, false],
    ["takes goods back", ReturnKind.GOODS, UndoStage.UNDO_DONE, false],
  ])(
    "asks only for more money while a claim without goods stands (%s)",
    (_n, returnKind, stage, moneyOnly) => {
      render(
        view(
          makeOrder("o1", OrderStatus.COMPLETED),
          makeUndoList([makeUndo({ returnKind, stage })], {
            canRequestReturn: true,
          }),
        ),
      );
      const names = ["Yêu cầu trả hàng", "Yêu cầu hoàn thêm tiền"];
      const shown = names.filter((name) =>
        screen.queryByRole("button", { name }),
      );
      expect(shown).toEqual([names[moneyOnly ? 1 : 0]]);
    },
  );

  it("Order lifecycle: a completed order that is not delivered is not called closed - no closed text while the window is open", () => {
    render(
      view(
        makeOrder("o1", OrderStatus.COMPLETED, {
          deliveredAt: "",
          returnWindowEndsAt: iso(NOW.getTime() + DAY),
        }),
      ),
    );
    expect(screen.queryByText(/Đã hết thời hạn trả hàng/)).toBeNull();
    expect(screen.queryByText(/Có thể gửi yêu cầu/)).toBeNull();
    expect(
      screen.queryAllByRole("button", { name: "Yêu cầu trả hàng" }),
    ).toHaveLength(0);
  });

  it.each([
    ["PENDING", UndoStage.RETURN_WAITING_SELLER],
    ["APPROVED", UndoStage.REFUND_SCHEDULED],
  ])(
    "Order lifecycle: a shipped order with an open return still offers receipt - receipt offered while a return is open (%s)",
    async (_n, stage) => {
      render(
        view(
          makeOrder("o1", OrderStatus.SHIPPED, { deliveredAt: DELIVERED }),
          makeUndoList([makeUndo({ stage })]),
        ),
      );
      const buttons = screen.getAllByRole("button", {
        name: "Đã nhận được hàng",
      });
      expect(buttons).toHaveLength(1);
      const user = setupUser();
      await user.click(buttons[0]);
      expect(
        screen.getByText("Xác nhận bạn đã nhận được hàng?", { exact: false }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("button", { name: "Đã nhận đủ hàng" }),
      ).toBeInTheDocument();
    },
  );

  it("Order lifecycle: a shipped order offers receipt and return instead of cancel - receipt is absent on non-shipped orders", () => {
    for (const st of [
      OrderStatus.PENDING,
      OrderStatus.PAID,
      OrderStatus.COMPLETED,
    ]) {
      const { unmount } = render(view(makeOrder("o1", st)));
      expect(
        screen.queryByRole("button", { name: "Đã nhận được hàng" }),
      ).toBeNull();
      unmount();
    }
  });
});

describe("OrderDetailView accessibility", () => {
  it.each([
    ["shipped", OrderStatus.SHIPPED],
    ["completed", OrderStatus.COMPLETED],
    ["cancelled", OrderStatus.CANCELLED],
  ])("a %s order has no axe violations", async (_name, status) => {
    render(view(makeOrder("o1", status, { trackingNumber: "TRK9" })));
    expect(await violations(document.body)).toEqual([]);
  });

  it("keeps the tab when a list that failed is read at the next try", () => {
    const order = makeOrder("order-1234-abcd");
    const { rerender } = render(view(order, { status: "unavailable" }));
    rerender(view(order, makeUndoList([makeUndo()])));
    expect(screen.getByRole("tab", { name: "Hành trình" })).toHaveAttribute(
      "aria-selected",
      "true",
    );
  });
});
