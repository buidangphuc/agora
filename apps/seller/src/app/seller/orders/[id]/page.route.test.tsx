import { render, screen } from "@testing-library/react";
import { notFound } from "next/navigation";
import { beforeEach, expect, it, vi } from "vitest";

import { getOrder, listSellerOrders } from "@/lib/gateway/orders";
import {
  CancelReason,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import SellerOrderDetailPage from "./page";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/seller/orders/o1",
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: () => ({ id: "seller-1", name: "S", scopes: [] }),
}));
vi.mock("@/lib/gateway/orders", () => ({
  getOrder: vi.fn(),
  listSellerOrders: vi.fn(),
  getTracking: vi.fn(async () => ({ status: "waiting" })),
}));
vi.mock("@/lib/gateway/undos", () => ({ listOrderUndos: vi.fn() }));
vi.mock("@/lib/gateway/disputes", () => ({ listOrderDisputes: vi.fn() }));
vi.mock("@/lib/gateway/payment", () => ({
  getOrderStatement: vi.fn(async () => ({ status: "none" })),
}));
vi.mock("@/features/seller/actions", () => ({
  shipOrderAction: vi.fn(),
  approveReturnAction: vi.fn(),
  rejectReturnAction: vi.fn(),
  refundReturnAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }),
}));

function order(id: string, recipientName: string) {
  return {
    id,
    buyerId: "buyer-1",
    sellerId: "seller-1",
    status: OrderStatus.PAID,
    totalAmount: 250000,
    xuAmount: 0,
    orderValue: 250000,
    itemsSubtotal: 250000,
    shippingFee: 0,
    paymentMethod: PaymentMethod.COD,
    currency: "VND",
    discountAmount: 0,
    voucherCode: "",
    checkoutId: "",
    platformVoucherCode: "",
    platformDiscountAmount: 0,
    recipientName,
    phone: "0900000000",
    addressFull: "1 Lê Lợi",
    trackingNumber: "",
    shipFromName: "",
    estimatedDeliveryAt: "",
    items: [],
    createdAt: "",
    paidAt: "",
    paymentDueAt: "",
    shipBy: "",
    shippedAt: "",
    completedAt: "",
    returnWindowEndsAt: "",
    autoCompleteAt: "",
    cancelReason: CancelReason.UNSPECIFIED,
  };
}

const ORDERS = [
  order("first111-0001", "Người Nhận Một"),
  order("second22-0002", "Người Nhận Hai"),
];

async function open(id: string) {
  render(
    await SellerOrderDetailPage({
      params: Promise.resolve({ id }),
      searchParams: Promise.resolve({}),
    }),
  );
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(listSellerOrders).mockResolvedValue(ORDERS);
  vi.mocked(getOrder).mockImplementation(
    async (id) => ORDERS.find((o) => o.id === id) ?? null,
  );
});

it("renders the order named by the route id", async () => {
  await open("second22-0002");
  expect(
    screen.getByRole("heading", { level: 1, name: "Đơn hàng #second22" }),
  ).toBeInTheDocument();
  expect(document.body).toHaveTextContent("Người Nhận Hai");
  expect(document.body).not.toHaveTextContent("Người Nhận Một");
  expect(notFound).not.toHaveBeenCalled();
});

it("answers not found for an id the seller has no order for", async () => {
  await open("third333-0003");
  expect(notFound).toHaveBeenCalled();
  expect(document.body).not.toHaveTextContent("Người Nhận");
});
