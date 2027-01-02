import { shipOrderAction } from "@/features/order/actions";
import type { ViewOrder } from "@/lib/gateway/orders";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { BulkShipSelectionProvider } from "./BulkShipSelection";
import { SellerOrdersTable } from "./SellerOrdersTable";

vi.mock("@/features/order/actions", () => ({
  shipOrderAction: vi.fn(),
  bulkShipOrdersAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

function order(
  id: string,
  status: OrderStatus,
  paymentMethod: PaymentMethod,
): ViewOrder {
  return {
    id,
    buyerId: "b",
    sellerId: "me",
    status,
    totalAmount: 1000,
    xuAmount: 0,
    orderValue: 1000,
    itemsSubtotal: 1000,
    shippingFee: 0,
    paymentMethod,
    currency: "VND",
    discountAmount: 0,
    voucherCode: "",
    checkoutId: "",
    platformVoucherCode: "",
    platformDiscountAmount: 0,
    recipientName: `Khach ${id}`,
    phone: "0900000000",
    addressFull: "addr",
    trackingNumber: "",
    items: [],
    createdAt: "01/10/2026",
    paidAt: "",
    paymentDueAt: "",
    shipBy: "",
    shippedAt: "",
    completedAt: "",
    returnWindowEndsAt: "",
  } as unknown as ViewOrder;
}

describe("SellerOrdersTable selection", () => {
  it("Bulk ship: only shippable rows can be selected: checkbox only on shippable rows", () => {
    const orders = [
      order("paid0001", OrderStatus.PAID, PaymentMethod.COD),
      order("cod00001", OrderStatus.PENDING, PaymentMethod.COD),
      order("onl00001", OrderStatus.PENDING, PaymentMethod.MOCK_MOMO),
      order("shp00001", OrderStatus.SHIPPED, PaymentMethod.COD),
      order("can00001", OrderStatus.CANCELLED, PaymentMethod.COD),
    ];
    render(
      <BulkShipSelectionProvider>
        <SellerOrdersTable orders={orders} />
      </BulkShipSelectionProvider>,
    );
    const names = screen
      .getAllByRole("checkbox")
      .map((c) => c.getAttribute("aria-label"))
      .filter((n) => n?.startsWith("Chọn đơn #"))
      .sort();
    expect(names).toEqual(["Chọn đơn #cod00001", "Chọn đơn #paid0001"]);
  });
});

describe("SellerOrdersTable hand-over", () => {
  it("offers the hand-over only for an order to ship, and asks first", () => {
    render(
      <BulkShipSelectionProvider>
        <SellerOrdersTable
          orders={[
            order("paid0001", OrderStatus.PAID, PaymentMethod.MOCK_MOMO),
            order("cod00001", OrderStatus.PENDING, PaymentMethod.COD),
            order("onl00001", OrderStatus.PENDING, PaymentMethod.MOCK_MOMO),
            order("shp00001", OrderStatus.SHIPPED, PaymentMethod.COD),
          ]}
        />
      </BulkShipSelectionProvider>,
    );
    const offered = screen
      .getAllByRole("row")
      .filter((row) =>
        within(row).queryByRole("button", { name: "Giao cho Chuồn Chuồn" }),
      )
      .map((row) => within(row).getByRole("link", { name: /^#/ }).textContent);
    expect(offered).toEqual(["#paid0001", "#cod00001"]);

    fireEvent.click(
      screen.getAllByRole("button", { name: "Giao cho Chuồn Chuồn" })[1],
    );
    expect(screen.getByRole("dialog")).toHaveTextContent("Đơn #cod00001");
    expect(shipOrderAction).not.toHaveBeenCalled();
  });
});

describe("SellerOrdersTable status", () => {
  it("a delivered order reads Đã giao", () => {
    render(
      <BulkShipSelectionProvider>
        <SellerOrdersTable
          orders={[
            {
              ...order("shp00001", OrderStatus.SHIPPED, PaymentMethod.COD),
              deliveredAt: "2026-10-03T03:00:00.000Z",
            },
          ]}
        />
      </BulkShipSelectionProvider>,
    );
    expect(screen.getByText("Đã giao")).toBeInTheDocument();
  });
});

describe("SellerOrdersTable columns", () => {
  it("puts the total and the status before the product", () => {
    render(
      <BulkShipSelectionProvider orderIds={[]}>
        <SellerOrdersTable orders={[]} />
      </BulkShipSelectionProvider>,
    );
    const heads = screen
      .getAllByRole("columnheader")
      .map((head) => head.textContent);
    expect(heads.indexOf("Tổng tiền")).toBeLessThan(heads.indexOf("Sản phẩm"));
    expect(heads.indexOf("Trạng thái")).toBeLessThan(heads.indexOf("Sản phẩm"));
  });
});

describe("SellerOrdersTable amounts", () => {
  it("shows the value of an order that was bought with xu", () => {
    const free = {
      ...order("xu000001", OrderStatus.PAID, PaymentMethod.NOT_NEEDED),
      totalAmount: 0,
      xuAmount: 100000,
      orderValue: 100000,
    };
    render(
      <BulkShipSelectionProvider>
        <SellerOrdersTable orders={[free]} />
      </BulkShipSelectionProvider>,
    );
    expect(screen.getAllByText(/100\.000/).length).toBeGreaterThan(0);
  });
});

describe("SellerOrdersTable on a phone", () => {
  it("stacks the order rows on a phone", () => {
    render(
      <BulkShipSelectionProvider>
        <SellerOrdersTable
          orders={[
            order("paid0001", OrderStatus.PAID, PaymentMethod.MOCK_MOMO),
          ]}
        />
      </BulkShipSelectionProvider>,
    );
    expect(screen.getByRole("table")).toHaveClass("max-md:block");
    const row = screen.getAllByRole("row")[1];
    expect(within(row).getByText("Người nhận")).toHaveClass("md:hidden");
    expect(
      within(row).getByRole("link", { name: "Chi tiết" }).closest("td"),
    ).toHaveClass("max-md:w-full");
  });
});
