import { GoodwillReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { Timestamp } from "@bufbuild/protobuf";
import {
  Order,
  OrderStatus,
  OrderUndo,
  ReturnReason,
  SagaStepKind,
  SagaStepStatus,
  UndoAction,
  UndoBearer,
  UndoChannel,
  UndoKind,
  UndoStage,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { mapOrder } from "@fe-platform/contract/views/orders";
import {
  type ViewUndo,
  mapUndo,
  undoBadge,
  undoFacts,
  undoSentence,
} from "@fe-platform/contract/views/undos";
import { violations } from "@fe-platform/ui/testing/axe";

import { createGoodwillRefundAction } from "@/features/finance/goodwillActions";
import { getOrderSaga, getStaffOrder } from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";
import { listOrderUndos, quoteUndo } from "@/lib/gateway/undos";

import OrderPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: () => "t",
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(),
}));
vi.mock("@/lib/gateway/orders", () => ({
  getOrderSaga: vi.fn(),
  getStaffOrder: vi.fn(),
}));
vi.mock("@/lib/gateway/undos", () => ({
  listOrderUndos: vi.fn(),
  quoteUndo: vi.fn(),
}));
vi.mock("@/features/undos/actions", () => ({
  quoteUndoAction: vi.fn(async () => ({
    status: "ok",
    quote: {
      asked: 1000,
      money: 1000,
      xu: 0,
      goods: 0,
      shipping: 0,
      platformVoucher: 0,
      channel: UndoChannel.UNSPECIFIED,
      goodsLeft: 100000,
      shippingLeft: 0,
    },
  })),
  retryUndoBookingAction: vi.fn(),
}));
vi.mock("@/features/finance/goodwillActions", () => ({
  createGoodwillRefundAction: vi.fn(),
}));

vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const accepted = {
  status: "ok" as const,
  quote: {
    asked: 0,
    money: 0,
    xu: 0,
    goods: 0,
    shipping: 0,
    platformVoucher: 0,
    channel: UndoChannel.UNSPECIFIED,
    goodsLeft: 100000,
    shippingLeft: 0,
  },
};

const undo = (over: Partial<ViewUndo> = {}): ViewUndo => ({
  ...mapUndo(new OrderUndo()),
  key: "u-1",
  undoId: "u-1",
  returnId: "r-1",
  orderId: "o-1",
  kind: UndoKind.RETURN,
  stage: UndoStage.SELLER_OWES_CASH,
  money: 20000,
  ...over,
});

const returnReader = (...more: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({
    id: "m",
    name: "m",
    scopes: ["order.view", "return.view", ...more],
  });

const open = async () =>
  render(await OrderPage({ params: Promise.resolve({ orderId: "o-1" }) }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "m",
    name: "m",
    scopes: ["order.view"],
  });
  vi.mocked(getStaffOrder).mockResolvedValue({
    status: "ok",
    order: mapOrder(
      new Order({ id: "o-1", buyerId: "u-1", status: OrderStatus.PAID }),
    ),
  });
  vi.mocked(getOrderSaga).mockResolvedValue({ status: "ok", steps: [] });
  vi.mocked(listOrderUndos).mockResolvedValue({ status: "ok", undos: [] });
  vi.mocked(quoteUndo).mockResolvedValue(accepted);
});
afterEach(cleanup);

describe("the page of one order", () => {
  it("shows no action and no returns with order.view alone", async () => {
    await open();
    expect(screen.getByText("Đã thanh toán")).toBeInTheDocument();
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(listOrderUndos).not.toHaveBeenCalled();
    expect(screen.queryByRole("heading", { name: "Hoàn và trả" })).toBeNull();
  });

  it("links the payment only with payment.view", async () => {
    await open();
    expect(screen.queryByRole("link", { name: "Xem thanh toán" })).toBeNull();
    cleanup();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "m",
      name: "m",
      scopes: ["order.view", "payment.view"],
    });
    await open();
    expect(
      screen.getByRole("link", { name: "Xem thanh toán" }),
    ).toHaveAttribute("href", "/admin/payments?order=o-1");
  });

  it("links the buyer to the customer page", async () => {
    vi.mocked(getStaffOrder).mockResolvedValue({
      status: "ok",
      order: mapOrder(
        new Order({ id: "o-1", buyerId: "u-1", status: OrderStatus.PAID }),
      ),
    });
    await open();
    expect(screen.getByRole("link", { name: "u-1" })).toHaveAttribute(
      "href",
      "/admin/customers/u-1",
    );
  });

  it("calls nothing else when the order is refused", async () => {
    vi.mocked(getStaffOrder).mockResolvedValue({ status: "unavailable" });
    await open();
    expect(screen.getByRole("alert")).toBeInTheDocument();
    expect(getOrderSaga).not.toHaveBeenCalled();
  });

  it("offers a goodwill refund as the quote answers", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "m",
      name: "m",
      scopes: ["order.view", "payment.refund"],
    });
    const button = () => screen.queryByRole("button", { name: "Hoàn tiền" });
    await open();
    expect(quoteUndo).toHaveBeenCalledWith({
      orderId: "o-1",
      goods: 0,
      shipping: 0,
    });
    expect(button()).not.toBeNull();

    cleanup();
    vi.mocked(quoteUndo).mockResolvedValue({
      status: "refused",
      reason: "ORDER_NOT_REFUNDABLE",
      goodsLeft: 0,
      shippingLeft: 0,
    });
    await open();
    expect(button()).toBeNull();
    expect(screen.queryByText("Chưa tính được số tiền hoàn.")).toBeNull();

    cleanup();
    vi.mocked(quoteUndo).mockResolvedValue({ status: "unavailable" });
    const { container } = await open();
    expect(button()).toBeNull();
    expect(
      screen.getByText("Chưa tính được số tiền hoàn."),
    ).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
    expect(await violations(container)).toEqual([]);

    cleanup();
    vi.mocked(quoteUndo).mockClear();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "m",
      name: "m",
      scopes: ["order.view"],
    });
    await open();
    expect(button()).toBeNull();
    expect(quoteUndo).not.toHaveBeenCalled();
  });

  it("draws every stage for staff", async () => {
    returnReader("return.decide", "refund.decide");
    const stages = Object.values(UndoStage).filter(
      (v): v is UndoStage => typeof v === "number",
    );
    const staffActions = [
      UndoAction.APPROVE,
      UndoAction.REJECT,
      UndoAction.REFUND_NOW,
      UndoAction.CLOSE_CASH,
      UndoAction.RETRY_BOOKING,
    ];
    const undos = stages.map((stage, i) =>
      undo({
        key: `u-${stage}`,
        stage,
        asked: 30000,
        borneBy: UndoBearer.AGORA,
        actions: i === 1 ? [...staffActions, UndoAction.REQUEST_RETURN] : [],
      }),
    );
    vi.mocked(listOrderUndos).mockResolvedValue({ status: "ok", undos });
    const { container } = await open();
    const method = mapOrder(new Order()).paymentMethod;
    expect(
      screen.getAllByTestId("undo-badge").map((e) => e.textContent),
    ).toEqual(undos.map((u) => undoBadge(u.stage, "vi", "staff")));
    expect(
      screen.getAllByTestId("undo-sentence").map((e) => e.textContent),
    ).toEqual(undos.map((u) => undoSentence(u, "staff", method)));
    for (const u of undos) {
      for (const fact of undoFacts(u, "staff")) {
        expect(screen.getAllByText(fact).length).toBeGreaterThan(0);
      }
    }
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Duyệt",
      "Từ chối",
      "Hoàn tiền",
      "Đóng khoản tiền mặt",
      "Ghi sổ lại",
    ]);
    expect(await violations(container)).toEqual([]);
  });

  it("names the variant and the combo of each product", async () => {
    vi.mocked(getStaffOrder).mockResolvedValue({
      status: "ok",
      order: mapOrder(
        new Order({
          id: "o-1",
          buyerId: "u-1",
          status: OrderStatus.PAID,
          items: [
            { id: "i-1", title: "Áo thun", variantName: "Đỏ", quantity: 2 },
            { id: "i-2", title: "Mũ", bundleId: "b-1", quantity: 1 },
          ],
        }),
      ),
    });
    const { container } = await open();
    const products = screen
      .getAllByRole("listitem")
      .map((li) => li.textContent);
    expect(products).toContain("Áo thun (Đỏ) × 2 · 0đ");
    expect(products).toContain("Mũ · Combo × 1 · 0đ");
    expect(await violations(container)).toEqual([]);
  });

  it("lists the lines, the reason with the note and the fee of a claim", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "m",
      name: "m",
      scopes: ["order.view", "refund.view"],
    });
    const line = {
      orderItemId: "i-1",
      title: "Áo thun",
      variantName: "Đỏ",
      quantity: 2,
      goodsValue: 120000,
      restock: null,
    };
    const claim = (over: Partial<ViewUndo>) =>
      undo({
        undoId: "",
        stage: UndoStage.RETURN_WAITING_SELLER,
        money: 0,
        returnReason: ReturnReason.DAMAGED,
        returnNote: "Hộp bị móp",
        ...over,
      });
    vi.mocked(listOrderUndos).mockResolvedValue({
      status: "ok",
      undos: [
        claim({
          key: "r-1",
          lines: [line],
          asked: 152000,
          money: 152000,
          estimated: true,
          shipping: 32000,
        }),
        claim({
          key: "r-2",
          returnNote: "",
          lines: [{ ...line, title: "", variantName: "" }],
        }),
      ],
    });
    const { container } = await open();
    const rows = (label: string) =>
      screen
        .getAllByText(label, { selector: "dt" })
        .map((dt) => dt.nextElementSibling?.textContent);
    expect(rows("Sản phẩm")).toEqual(["Áo thun (Đỏ) × 2", "2 sản phẩm"]);
    expect(rows("Lý do")).toEqual([
      "sản phẩm bị hư hỏngHộp bị móp",
      "sản phẩm bị hư hỏng",
    ]);
    expect(
      screen.getAllByText("Trong đó có 32.000đ phí vận chuyển."),
    ).toHaveLength(1);
    expect(await violations(container)).toEqual([]);
  });

  it("offers to close a dispute hold only with dispute.decide", async () => {
    vi.mocked(listOrderUndos).mockResolvedValue({
      status: "ok",
      undos: [
        undo({
          stage: UndoStage.IN_DISPUTE,
          actions: [UndoAction.CLOSE_DISPUTE_HOLD],
        }),
      ],
    });
    const button = () => screen.queryByTestId("undo-action-close-hold");
    returnReader("dispute.decide");
    await open();
    expect(button()).not.toBeNull();
    cleanup();
    returnReader("return.decide", "refund.decide");
    await open();
    expect(button()).toBeNull();
  });

  const NO_ANSWER =
    "Chưa nhận được kết quả. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần.";

  const press = async (name: string) => {
    const last = () => {
      const all = screen.getAllByRole("button", { name, hidden: true });
      return all[all.length - 1] as HTMLElement;
    };
    await waitFor(() => expect(last()).toBeEnabled());
    await act(async () => {
      fireEvent.click(last());
    });
  };

  it.each(["quote unavailable", "quote refused", "order unavailable"])(
    "keeps the open goodwill form and its id: %s",
    async (failure) => {
      vi.mocked(getPrincipal).mockReturnValue({
        id: "m",
        name: "m",
        scopes: ["order.view", "payment.refund"],
      });
      vi.mocked(createGoodwillRefundAction).mockResolvedValue({
        ok: false,
        error: NO_ANSWER,
      });
      const page = () =>
        OrderPage({ params: Promise.resolve({ orderId: "o-1" }) });
      const { rerender } = render(await page());
      await press("Hoàn tiền");
      fireEvent.change(screen.getByLabelText(/Tiền hàng/), {
        target: { value: "1000" },
      });
      fireEvent.change(screen.getByRole("combobox", { hidden: true }), {
        target: { value: String(GoodwillReason.LATE_DELIVERY) },
      });
      fireEvent.change(screen.getByLabelText(/^Ghi chú/), {
        target: { value: "Hàng lỗi" },
      });
      fireEvent.click(
        screen.getByRole("radio", { name: "Người bán", hidden: true }),
      );
      await press("Hoàn tiền");
      await press("Xác nhận hoàn tiền");

      if (failure === "order unavailable") {
        vi.mocked(getStaffOrder).mockResolvedValue({ status: "unavailable" });
      } else {
        vi.mocked(quoteUndo).mockResolvedValue(
          failure === "quote unavailable"
            ? { status: "unavailable" }
            : {
                status: "refused",
                reason: "ORDER_NOT_REFUNDABLE",
                goodsLeft: 0,
                shippingLeft: 0,
              },
        );
      }
      rerender(await page());

      expect(
        within(screen.getByRole("dialog")).getByText(NO_ANSWER),
      ).toBeInTheDocument();
      await press("Xác nhận hoàn tiền");
      const [first, second] = vi
        .mocked(createGoodwillRefundAction)
        .mock.calls.map((c) => [c[0], c[1]]);
      expect(second).toEqual(first);
    },
  );

  it("says that an order has nothing to give back", async () => {
    returnReader();
    await open();
    expect(
      screen.getByText("Chưa có yêu cầu trả hàng hay hoàn tiền"),
    ).toBeInTheDocument();
  });

  it("a failed read of the undos offers nothing", async () => {
    returnReader("return.decide", "refund.decide");
    vi.mocked(listOrderUndos).mockResolvedValue({ status: "unavailable" });
    const { container } = await open();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Chưa tải được phần hoàn và trả.",
    );
    expect(screen.queryByText(/Chưa có yêu cầu/)).toBeNull();
    expect(screen.queryByTestId(/^undo-/)).toBeNull();
    expect(screen.getAllByRole("button").map((b) => b.textContent)).toEqual([
      "Thử lại",
    ]);
    expect(screen.getByText("Đã thanh toán")).toBeInTheDocument();
    expect(await violations(container)).toEqual([]);
  });

  const delivered = () =>
    vi.mocked(getStaffOrder).mockResolvedValue({
      status: "ok",
      order: mapOrder(
        new Order({
          id: "o-1",
          status: OrderStatus.SHIPPED,
          trackingNumber: "AGR1",
          deliveredAt: Timestamp.fromDate(new Date("2026-10-18T18:00:00.000Z")),
        }),
      ),
    });

  const shown = (label: string) =>
    screen.getByText(label).parentElement as HTMLElement;

  it("shows the code and the time of delivery", async () => {
    delivered();
    await open();
    expect(shown("Mã vận đơn")).toHaveTextContent("AGR1");
    expect(shown("Đã giao lúc")).toHaveTextContent("2026-10-19 01:00");
    cleanup();
    vi.mocked(getStaffOrder).mockResolvedValue({
      status: "ok",
      order: mapOrder(new Order({ id: "o-1", status: OrderStatus.PAID })),
    });
    await open();
    expect(screen.queryByText("Mã vận đơn")).toBeNull();
    expect(screen.queryByText("Đã giao lúc")).toBeNull();
  });

  it("reads no shipment", async () => {
    await open();
    expect(screen.queryByRole("heading", { name: "Vận chuyển" })).toBeNull();
    expect(screen.queryByText("Chưa có vận đơn.")).toBeNull();
  });

  it("shows an unknown step of an order as unknown", async () => {
    vi.mocked(getOrderSaga).mockResolvedValue({
      status: "ok",
      steps: [
        {
          kind: 99 as SagaStepKind,
          status: 99 as SagaStepStatus,
          at: "",
          detail: "",
        },
      ],
    });
    await open();
    expect(
      screen.getByText("Bước không xác định · Không xác định"),
    ).toBeInTheDocument();
  });

  it("reads Đã giao after delivery", async () => {
    delivered();
    await open();
    expect(shown("Trạng thái")).toHaveTextContent("Đã giao");
  });

  it("names the goodwill refunds and their sum", async () => {
    returnReader();
    vi.mocked(getStaffOrder).mockResolvedValue({
      status: "ok",
      order: mapOrder(
        new Order({
          id: "o-1",
          buyerId: "u-1",
          status: OrderStatus.COMPLETED,
          directRefundedAmount: 20000n,
          xuAmount: 1500n,
        }),
      ),
    });
    vi.mocked(listOrderUndos).mockResolvedValue({
      status: "ok",
      undos: [undo({ kind: UndoKind.GOODWILL })],
    });
    const { container } = await open();
    expect(screen.getByText("Đã chấp nhận hoàn thiện chí")).toBeInTheDocument();
    expect(shown("Đã chấp nhận hoàn thiện chí")).toHaveTextContent("20.000đ");
    expect(shown("Xu")).toHaveTextContent("1.500 xu");
    expect(
      screen.getByRole("heading", { name: "Hoàn tiền thiện chí" }),
    ).toBeInTheDocument();
    expect(screen.getByTestId("undo-sentence")).toHaveTextContent(
      "Người bán chưa trả 20.000đ tiền mặt.",
    );
    expect(await violations(container)).toEqual([]);
  });
});
