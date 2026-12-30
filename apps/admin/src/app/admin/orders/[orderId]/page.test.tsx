import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  Order,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { mapOrder } from "@fe-platform/contract/views/orders";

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
});
