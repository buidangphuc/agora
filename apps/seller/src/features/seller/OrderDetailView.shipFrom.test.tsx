import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import type { ViewOrder } from "@/lib/gateway/orders";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { OrderDetailView } from "./OrderDetailView";

const base: ViewOrder = {
  id: "order-aaaa-1111",
  buyerId: "b1",
  sellerId: "s1",
  status: OrderStatus.PAID,
  statusText: "Đã thanh toán",
  totalAmount: 315000,
  xuAmount: 0,
  orderValue: 315000,
  itemsSubtotal: 310000,
  shippingFee: 25000,
  paymentMethod: PaymentMethod.MOCK_MOMO,
  paymentMethodText: "Ví điện tử",
  currency: "VND",
  discountAmount: 20000,
  voucherCode: "SHOP20",
  recipientName: "An",
  phone: "0900000000",
  addressFull: "1 Main, HCM",
  trackingNumber: "",
  createdAt: "01/10/2026",
  paidAt: "",
  paymentDueAt: "",
  shipBy: "",
  shippedAt: "",
  completedAt: "",
  returnWindowEndsAt: "",
  autoCompleteAt: "",
  cancelReason: 0,
  checkoutId: "c1",
  platformVoucherCode: "",
  platformDiscountAmount: 0,
  items: [],
  shipFromName: "Hà Nội",
  estimatedDeliveryAt: "2026-10-18T18:00:00.000Z",
};

const view = (order: ViewOrder) =>
  render(
    <OrderDetailView
      order={order}
      shipment={null}
      tab="items"
      tabHref={(t) => `?tab=${t}`}
    />,
  );

const shown = (label: string) =>
  screen.getByText(label).parentElement as HTMLElement;

describe("Shipping origin: the seller order page", () => {
  it("shows the sending province and the promised day", () => {
    view(base);
    expect(shown("Gửi từ")).toHaveTextContent("Hà Nội");
    expect(shown("Dự kiến giao")).toHaveTextContent("19/10/2026");
  });

  it("leaves out what is missing or no longer promised", () => {
    const older = view({ ...base, shipFromName: "", estimatedDeliveryAt: "" });
    expect(screen.queryByText("Gửi từ")).toBeNull();
    expect(screen.queryByText("Dự kiến giao")).toBeNull();
    older.unmount();

    view({
      ...base,
      status: OrderStatus.CANCELLED,
      statusText: "Đã hủy",
    });
    expect(shown("Gửi từ")).toHaveTextContent("Hà Nội");
    expect(screen.queryByText("Dự kiến giao")).toBeNull();
  });
});
