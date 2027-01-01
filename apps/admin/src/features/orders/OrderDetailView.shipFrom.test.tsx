import {
  Order,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { mapOrder } from "@fe-platform/contract/views/orders";
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { OrderDetailView } from "./OrderDetailView";

const origin = {
  shipFromName: "Hà Nội",
  estimatedDeliveryAt: "2026-10-18T18:00:00.000Z",
};

const order = (status: OrderStatus, over: Partial<typeof origin> = origin) => ({
  ...mapOrder(new Order({ id: "o-1", status })),
  ...over,
});

const view = (value: ReturnType<typeof order>) =>
  render(
    <OrderDetailView
      order={value}
      steps={[]}
      undos={null}
      canEdit={false}
      canForceCancel={false}
      canDecide={false}
      canRetry={false}
      canCloseHold={false}
      linkPayment={false}
    />,
  );

const shown = (label: string) =>
  screen.getByText(label).parentElement as HTMLElement;

describe("Shipping origin: the admin order page", () => {
  it("shows the sending province and the promised day", () => {
    view(order(OrderStatus.PAID));
    expect(shown("Gửi từ")).toHaveTextContent("Hà Nội");
    expect(shown("Dự kiến giao")).toHaveTextContent("19/10/2026");
  });

  it("leaves out what is missing or no longer promised", () => {
    const older = view(
      order(OrderStatus.PAID, { shipFromName: "", estimatedDeliveryAt: "" }),
    );
    expect(screen.queryByText("Gửi từ")).toBeNull();
    expect(screen.queryByText("Dự kiến giao")).toBeNull();
    older.unmount();

    view(order(OrderStatus.CANCELLED));
    expect(shown("Gửi từ")).toHaveTextContent("Hà Nội");
    expect(screen.queryByText("Dự kiến giao")).toBeNull();
  });
});
