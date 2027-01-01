import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, within } from "@testing-library/react";
import React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { setupUser } from "@/test/user";

import { OrderList } from "./OrderList";
import { makeOrder } from "./domain/orderFixtures";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }) }));
vi.mock("./actions", () => ({
  reorderAction: vi.fn(),
  cancelOrderAction: vi.fn(),
  createReturnRequestAction: vi.fn(),
  confirmReceiptAction: vi.fn(),
}));
vi.mock("@/features/order/undoActions", () => ({ quoteUndoAction: vi.fn() }));
vi.mock("@/features/review/ReviewModal", () => ({ ReviewModal: () => null }));

const SHARED_CHECKOUT = "Đặt cùng lúc với đơn khác";

describe("OrderList after delivery", () => {
  const rows = () =>
    render(
      <OrderList
        orders={[
          makeOrder("o-road", OrderStatus.SHIPPED),
          makeOrder("o-there", OrderStatus.SHIPPED, {
            deliveredAt: "2026-10-16T00:00:00.000Z",
          }),
        ]}
        status="all"
        shopNames={new Map()}
      />,
    );

  it("a row offers receipt only after delivery", () => {
    rows();
    const [road, there] = screen.getAllByTestId("order-card");
    const name = "Đã nhận được hàng";
    expect(within(road).queryByRole("button", { name })).toBeNull();
    expect(within(there).getByRole("button", { name })).toBeInTheDocument();
  });

  it("the badge reads Đã giao after delivery", () => {
    rows();
    const [road, there] = screen.getAllByTestId("order-status");
    expect(road).toHaveTextContent("Đang giao hàng");
    expect(there).toHaveTextContent("Đã giao");
  });
});

describe("OrderList", () => {
  it("renders a card per order with badge, items, total and actions", () => {
    render(
      <OrderList
        orders={[
          makeOrder("order-aaaa-1111"),
          makeOrder("order-bbbb-2222", OrderStatus.SHIPPED),
        ]}
        status="all"
        shopNames={new Map()}
      />,
    );
    expect(screen.getAllByTestId("order-card")).toHaveLength(2);
    expect(
      screen.getByText("Mã đơn: #order-aa", { exact: false }),
    ).toBeInTheDocument();
    expect(screen.getByText("Chờ xử lý")).toBeInTheDocument();
    expect(screen.getByText("Đang giao hàng")).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: "Xem chi tiết" })[0],
    ).toHaveAttribute("href", "/account/orders/order-aaaa-1111");
    expect(screen.getAllByRole("button", { name: "Mua lại" })).toHaveLength(2);
    // Cancel only on the pending order.
    expect(screen.getAllByRole("button", { name: "Hủy đơn" })).toHaveLength(1);
  });

  it("names the xu used on an order", () => {
    render(
      <OrderList
        orders={[
          makeOrder("order-aaaa-1111", OrderStatus.PAID, { xuAmount: 35200 }),
          makeOrder("order-bbbb-2222", OrderStatus.PAID),
        ]}
        status="all"
        shopNames={new Map()}
      />,
    );
    const [withXu, without] = screen.getAllByTestId("order-card");
    expect(withXu).toHaveTextContent("Đã dùng 35.200 xu");
    expect(without).not.toHaveTextContent("Đã dùng");
  });

  it("lets long addresses and tracking numbers wrap at 375px", () => {
    render(
      <OrderList
        orders={[
          {
            ...makeOrder("order-aaaa-1111", OrderStatus.SHIPPED),
            recipientName: "Nguyễn Văn A",
            addressFull: "1 Đường Lê Lợi",
            trackingNumber: "VN000000000000000000000000000001",
          },
        ]}
        status="all"
        shopNames={new Map()}
      />,
    );
    expect(screen.getByText(/Giao đến/).closest("p")).toHaveClass(
      "break-words",
    );
    expect(screen.getByText(/Mã vận đơn/)).toHaveClass("break-all");
  });

  it("offers review only on completed orders", () => {
    render(
      <OrderList
        orders={[
          makeOrder("o1", OrderStatus.COMPLETED),
          makeOrder("o2", OrderStatus.PAID),
        ]}
        status="all"
        shopNames={new Map()}
      />,
    );
    expect(screen.getAllByRole("button", { name: "Đánh giá" })).toHaveLength(1);
  });

  it("shows the real shop display name", () => {
    render(
      <OrderList
        orders={[makeOrder("o1")]}
        status="all"
        shopNames={new Map([["seller-abcdef-123", "Cửa hàng Hoa Mai"]])}
      />,
    );
    expect(screen.getByText("Cửa hàng Hoa Mai")).toBeInTheDocument();
    expect(screen.queryByText(/Shop #/)).toBeNull();
  });

  it("labels the orders that share a checkout and no other order", async () => {
    const { container } = render(
      <OrderList
        orders={[
          makeOrder("o1", OrderStatus.PAID, { checkoutId: "c1" }),
          makeOrder("o2", OrderStatus.PAID, { checkoutId: "c2" }),
          makeOrder("o3", OrderStatus.CANCELLED, { checkoutId: "c1" }),
          makeOrder("o4"),
          makeOrder("o5"),
        ]}
        status="all"
        shopNames={new Map()}
      />,
    );
    const labelled = screen
      .getAllByTestId("order-card")
      .map((card) => within(card).queryAllByText(SHARED_CHECKOUT).length);
    expect(labelled).toEqual([1, 0, 1, 0, 0]);
    expect(await violations(container)).toEqual([]);
  });

  it("falls back to Shop #<6 chars> for an empty name", () => {
    render(
      <OrderList
        orders={[makeOrder("o1")]}
        status="all"
        shopNames={new Map([["seller-abcdef-123", "  "]])}
      />,
    );
    expect(screen.getByText("Shop #seller")).toBeInTheDocument();
  });

  it("loads the first card's thumbnails eagerly and the rest lazily", () => {
    render(
      <OrderList
        orders={[
          makeOrder("o1"),
          makeOrder("o2"),
          makeOrder("o3"),
          makeOrder("o4"),
        ]}
        status="all"
        shopNames={new Map()}
      />,
    );
    const imgs = screen.getAllByRole("img", { name: "Áo thun" });
    expect(imgs).toHaveLength(4);
    expect(imgs[0]).toHaveAttribute("loading", "eager");
    for (const img of imgs.slice(1)) {
      expect(img).toHaveAttribute("loading", "lazy");
    }
  });

  it("keeps the thumbnail box when an item has no image", () => {
    const order = makeOrder("o1");
    order.items[0].imageUrl = "";
    render(<OrderList orders={[order]} status="all" shopNames={new Map()} />);
    expect(screen.getByRole("img", { name: "Không có ảnh" })).toHaveClass(
      "aspect-square",
    );
  });

  it("shows Empty with a shopping action for the all tab", () => {
    render(<OrderList orders={[]} status="all" shopNames={new Map()} />);
    expect(screen.getByText("Bạn chưa có đơn hàng nào")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Mua sắm ngay" })).toHaveAttribute(
      "href",
      "/",
    );
  });

  it("shows Empty with a way back for another tab", () => {
    render(<OrderList orders={[]} status="cancelled" shopNames={new Map()} />);
    expect(
      screen.getByRole("link", { name: "Xem tất cả đơn hàng" }),
    ).toHaveAttribute("href", "/account/orders");
  });
});

const NOW = new Date("2026-10-17T10:00:00.000Z");
const iso = (ms: number) => new Date(ms).toISOString();
const HOUR = 3_600_000;

function list(orders: ReturnType<typeof makeOrder>[]) {
  return <OrderList orders={orders} status="all" shopNames={new Map()} />;
}

describe("OrderList lifecycle", () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(NOW);
  });
  afterEach(() => vi.useRealTimers());

  it("Order lifecycle: an unpaid online order shows its deadline and the retry link - unpaid online order shows deadline and retry link", () => {
    render(
      list([
        makeOrder("order-aaaa-1111", OrderStatus.PENDING, {
          paymentMethod: PaymentMethod.MOCK_MOMO,
          paymentDueAt: iso(NOW.getTime() + HOUR),
        }),
      ]),
    );
    expect(screen.getByText(/Hạn thanh toán:.*2026/)).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Thanh toán lại" }),
    ).toHaveAttribute("href", "/checkout/pay/order-aaaa-1111");
    expect(
      screen.queryByText(new RegExp(["Thanh toán", "ngay"].join(" "))),
    ).toBeNull();
  });

  it("Order lifecycle: a COD order shows no deadline and no pay action - cod order has no deadline or pay action", () => {
    render(list([makeOrder("o1", OrderStatus.PENDING)]));
    expect(screen.queryByText(/Hạn thanh toán/)).toBeNull();
    expect(screen.queryByText(/Thanh toán lại/)).toBeNull();
    expect(screen.queryByText(/Đã hết hạn thanh toán/)).toBeNull();
  });

  it("Order lifecycle: the pay action disappears at the deadline instant - pay link becomes expiry text at the deadline instant", () => {
    const due = NOW.getTime() + HOUR;
    const order = makeOrder("o1", OrderStatus.PENDING, {
      paymentMethod: PaymentMethod.MOCK_MOMO,
      paymentDueAt: iso(due),
    });
    vi.setSystemTime(due - 1);
    const first = render(list([order]));
    expect(
      screen.getByRole("link", { name: "Thanh toán lại" }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/Đã hết hạn thanh toán/)).toBeNull();
    first.unmount();

    vi.setSystemTime(due);
    render(list([order]));
    expect(screen.getByText(/Đã hết hạn thanh toán/)).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Thanh toán lại" })).toBeNull();
  });

  it("Order lifecycle: an order with no deadline keeps its pay action - legacy order without deadline shows no deadline text", () => {
    render(
      list([
        makeOrder("o1", OrderStatus.PENDING, {
          paymentMethod: PaymentMethod.MOCK_MOMO,
          paymentDueAt: "",
        }),
      ]),
    );
    expect(screen.queryByText(/Hạn thanh toán/)).toBeNull();
    expect(
      screen.getByRole("link", { name: "Thanh toán lại" }),
    ).toBeInTheDocument();
  });

  it("a cancelled order shows Đã hủy and no pay link", () => {
    render(
      list([
        makeOrder("o1", OrderStatus.CANCELLED, {
          paymentMethod: PaymentMethod.MOCK_MOMO,
          paymentDueAt: iso(NOW.getTime() + HOUR),
        }),
      ]),
    );
    expect(screen.getByTestId("order-status")).toHaveTextContent("Đã hủy");
    expect(screen.queryByRole("link", { name: "Thanh toán lại" })).toBeNull();
    expect(screen.queryByText(/Hạn thanh toán/)).toBeNull();
  });

  it("Order lifecycle: a shipped order row offers receipt on the buyer list - shipped row offers receipt", async () => {
    render(
      <OrderList
        orders={[
          makeOrder("o-shipped", OrderStatus.SHIPPED, {
            deliveredAt: "2026-10-16T00:00:00.000Z",
          }),
          makeOrder("o-paid", OrderStatus.PAID),
          makeOrder("o-done", OrderStatus.COMPLETED),
        ]}
        status="all"
        shopNames={new Map()}
      />,
    );
    const cards = screen.getAllByTestId("order-card");
    expect(cards).toHaveLength(3);
    const receipt = (i: number) =>
      within(cards[i]).queryAllByRole("button", { name: "Đã nhận được hàng" });
    expect(receipt(0)).toHaveLength(1);
    expect(receipt(1)).toHaveLength(0);
    expect(receipt(2)).toHaveLength(0);

    const user = setupUser();
    await user.click(receipt(0)[0]);
    expect(
      screen.getByText("Xác nhận bạn đã nhận được hàng?", { exact: false }),
    ).toBeInTheDocument();
  });
});
