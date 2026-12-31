import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { Timestamp } from "@bufbuild/protobuf";
import {
  Order,
  OrderReturn,
  OrderStatus,
  ReturnKind,
  ReturnStatus,
  UndoMoneyState,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { mapOrder, mapReturn } from "@fe-platform/contract/views/orders";
import { violations } from "@fe-platform/ui/testing/axe";

import {
  getOrderSaga,
  getOrderShipment,
  getStaffOrder,
  listReturnsOfOrder,
} from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";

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
  getOrderShipment: vi.fn(),
  getStaffOrder: vi.fn(),
  listReturnsOfOrder: vi.fn(),
}));

vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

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
    order: mapOrder(new Order({ id: "o-1", status: OrderStatus.PAID })),
  });
  vi.mocked(getOrderShipment).mockResolvedValue({ status: "not_found" });
  vi.mocked(getOrderSaga).mockResolvedValue({ status: "ok", steps: [] });
});
afterEach(cleanup);

describe("the page of one order", () => {
  it("shows no action and no returns with order.view alone", async () => {
    await open();
    expect(screen.getByText("Đã thanh toán")).toBeInTheDocument();
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(listReturnsOfOrder).not.toHaveBeenCalled();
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
    expect(getOrderShipment).not.toHaveBeenCalled();
    expect(getOrderSaga).not.toHaveBeenCalled();
  });

  it.each([
    [OrderStatus.PAID, true, false, true],
    [OrderStatus.SHIPPED, true, false, true],
    [OrderStatus.COMPLETED, true, false, true],
    [OrderStatus.COMPLETED, false, true, true],
    [OrderStatus.COMPLETED, false, false, false],
    [OrderStatus.SHIPPED, false, true, true],
    [OrderStatus.SHIPPED, false, false, false],
    [OrderStatus.PENDING, false, false, false],
    [OrderStatus.CANCELLED, true, false, false],
  ])(
    "offers a goodwill refund for status %s paid online %s delivered %s: %s",
    async (status, paid, delivered, offered) => {
      vi.mocked(getPrincipal).mockReturnValue({
        id: "m",
        name: "m",
        scopes: ["order.view", "payment.refund"],
      });
      vi.mocked(getStaffOrder).mockResolvedValue({
        status: "ok",
        order: mapOrder(
          new Order({
            id: "o-1",
            status,
            paidAt: paid ? Timestamp.fromDate(new Date(0)) : undefined,
            deliveredAt: delivered
              ? Timestamp.fromDate(new Date(0))
              : undefined,
          }),
        ),
      });
      await open();
      expect(screen.queryByRole("button", { name: "Hoàn tiền" }) !== null).toBe(
        offered,
      );
    },
  );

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
    expect(getOrderShipment).not.toHaveBeenCalled();
    expect(screen.queryByRole("heading", { name: "Vận chuyển" })).toBeNull();
  });

  it("reads Đã giao after delivery", async () => {
    delivered();
    await open();
    expect(shown("Trạng thái")).toHaveTextContent("Đã giao");
  });

  it("names the goodwill refunds and their sum", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "m",
      name: "m",
      scopes: ["order.view", "return.view"],
    });
    vi.mocked(getStaffOrder).mockResolvedValue({
      status: "ok",
      order: mapOrder(
        new Order({
          id: "o-1",
          buyerId: "u-1",
          status: OrderStatus.COMPLETED,
          directRefundedAmount: 20000n,
        }),
      ),
    });
    vi.mocked(listReturnsOfOrder).mockResolvedValue({
      status: "ok",
      returns: [
        mapReturn(
          new OrderReturn({
            id: "r-1",
            kind: ReturnKind.REFUND_ONLY,
            status: ReturnStatus.REFUND_DECIDED,
            refundAmount: 20000n,
            cashPart: 20000n,
            moneyState: UndoMoneyState.SELLER_OWES,
          }),
        ),
      ],
    });
    const { container } = await open();
    expect(screen.getByText("Đã hoàn thiện chí")).toBeInTheDocument();
    expect(screen.getByRole("listitem")).toHaveTextContent(
      "Hoàn tiền thiện chí",
    );
    expect(screen.getByRole("listitem")).toHaveTextContent("r-1");
    expect(screen.getByRole("listitem")).toHaveTextContent(
      "Người bán chưa trả",
    );
    expect(await violations(container)).toEqual([]);
  });
});
