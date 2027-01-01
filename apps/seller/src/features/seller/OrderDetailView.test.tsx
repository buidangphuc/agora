import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { formatPrice } from "@/components/ui/format";
import type { ViewOrder, ViewOrderItem } from "@/lib/gateway/orders";
import {
  CancelReason,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { OrderDetailView } from "./OrderDetailView";

const line = (
  id: string,
  unitPrice: number,
  over: Partial<ViewOrderItem> = {},
): ViewOrderItem => ({
  id,
  listingId: `l-${id}`,
  variantId: "",
  title: `Sản phẩm ${id}`,
  variantName: "",
  quantity: 2,
  unitPrice,
  imageUrl: "",
  bundleId: "",
  bundleDiscount: 0,
  ...over,
});

const mixed: ViewOrder = {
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
  shipFromName: "",
  estimatedDeliveryAt: "",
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
  items: [
    line("a", 100000, { bundleId: "bundle-1", bundleDiscount: 40000 }),
    line("b", 50000, { bundleId: "bundle-1", bundleDiscount: 20000 }),
    line("c", 35000),
  ],
};

const view = (order: ViewOrder) =>
  render(
    <OrderDetailView order={order} tab="items" tabHref={(t) => `?tab=${t}`} />,
  );

const row = (id: string) =>
  within(screen.getByText(`Sản phẩm ${id}`).closest("tr") as HTMLElement);

const lastCell = (id: string) => row(id).getAllByRole("cell").at(-1);

const dong = (text: string | null | undefined) =>
  Number((text ?? "").replace(/\D/g, ""));

describe("Order visibility: bundle lines of the seller order", () => {
  it("tags the bundle lines of a mixed order and the line totals add up to the goods amount", () => {
    view(mixed);

    expect(row("a").getByText("Combo")).toBeInTheDocument();
    expect(row("a").getByText(/Giảm giá combo/)).toHaveTextContent(
      `-${formatPrice(40000)}`,
    );
    expect(row("b").getByText("Combo")).toBeInTheDocument();
    expect(row("b").getByText(/Giảm giá combo/)).toHaveTextContent(
      `-${formatPrice(20000)}`,
    );
    expect(row("c").queryByText("Combo")).toBeNull();
    expect(row("c").queryByText(/Giảm giá combo/)).toBeNull();

    const totals = ["a", "b", "c"].map((id) => dong(lastCell(id)?.textContent));
    expect(totals).toEqual([160000, 80000, 70000]);
    expect(totals.reduce((sum, t) => sum + t, 0)).toBe(mixed.itemsSubtotal);
  });

  it("tags a bundle line whose share of the discount is zero without a discount", () => {
    view({
      ...mixed,
      items: [line("a", 100000, { bundleId: "bundle-1" })],
    });
    expect(row("a").getByText("Combo")).toBeInTheDocument();
    expect(row("a").queryByText(/Giảm giá combo/)).toBeNull();
  });

  it("has no axe violations with bundle lines", async () => {
    const { container } = view(mixed);
    expect(await violations(container)).toEqual([]);
  });
});

describe("Direct refund on the seller order", () => {
  it("shows a goodwill refund above the order and in the summary", async () => {
    const { container } = view({
      ...mixed,
      paidAt: "01/10/2026",
      directRefundedAmount: 200000,
    });

    expect(screen.getByRole("status")).toHaveTextContent(
      "Bạn hoặc Agora đã chấp nhận hoàn 200.000đ cho đơn này. Kiểm tra trước khi gửi hàng.",
    );
    const label = screen.getByText("Đã chấp nhận hoàn thiện chí");
    expect(dong(label.parentElement?.textContent)).toBe(200000);
    expect(label.parentElement).toHaveTextContent("200.000đ");
    expect(await violations(container)).toEqual([]);
  });

  it("shows no shipping warning on a cash order whose seller still owes the refund", () => {
    view({
      ...mixed,
      status: OrderStatus.COMPLETED,
      paidAt: "",
      directRefundedAmount: 200000,
    });

    expect(screen.queryByText(/Kiểm tra trước khi gửi hàng/)).toBeNull();
    const label = screen.getByText("Đã chấp nhận hoàn thiện chí");
    expect(dong(label.parentElement?.textContent)).toBe(200000);
    expect(label.parentElement).toHaveTextContent("200.000đ");
  });

  it("shows no refund when nothing was given back", () => {
    view(mixed);
    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.queryByText("Đã chấp nhận hoàn thiện chí")).toBeNull();
  });
});

describe("A cancelled seller order", () => {
  it("a lost parcel does not say that stock went back", () => {
    view({
      ...mixed,
      status: OrderStatus.CANCELLED,
      cancelReason: CancelReason.PARCEL_LOST,
    });
    expect(screen.getByRole("status")).toHaveTextContent(
      "Tồn kho không được cộng lại",
    );
  });
});

describe("The seller sees who pays an order", () => {
  it("names the part of the buyer and the part that Agora pays with xu", () => {
    view({ ...mixed, totalAmount: 215000, xuAmount: 100000 });
    const paid = (label: string) =>
      dong(screen.getByText(label).parentElement?.textContent);
    expect(paid("Giá trị đơn hàng")).toBe(315000);
    expect(paid("Người mua trả")).toBe(215000);
    expect(paid("Agora trả bằng xu")).toBe(100000);
  });

  it("shows one total for an order without xu", () => {
    view(mixed);
    expect(screen.queryByText("Agora trả bằng xu")).toBeNull();
    expect(screen.getByText("Tổng thanh toán")).toBeInTheDocument();
  });
});
