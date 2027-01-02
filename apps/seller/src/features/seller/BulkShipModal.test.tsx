import { bulkShipOrdersAction } from "@/features/order/actions";
import type { ViewOrder } from "@/lib/gateway/orders";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { BulkShipBar } from "./BulkShipBar";
import { BulkShipSelectionProvider } from "./BulkShipSelection";
import { SellerOrdersTable } from "./SellerOrdersTable";

vi.mock("@/features/order/actions", () => ({
  shipOrderAction: vi.fn(),
  bulkShipOrdersAction: vi.fn(),
}));
const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

beforeEach(() => vi.clearAllMocks());

function order(id: string): ViewOrder {
  return {
    id,
    buyerId: "b",
    sellerId: "me",
    status: OrderStatus.PAID,
    totalAmount: 1000,
    xuAmount: 0,
    orderValue: 1000,
    itemsSubtotal: 1000,
    shippingFee: 0,
    paymentMethod: PaymentMethod.COD,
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

describe("BulkShipModal", () => {
  it("Bulk ship: failed rows stay selected and shipped rows leave: failed rows stay selected", async () => {
    const orders = [order("ord00001"), order("ord00002"), order("ord00003")];
    vi.mocked(bulkShipOrdersAction).mockResolvedValue({
      ok: true,
      data: {
        results: [
          { orderId: "ord00001", ok: true },
          { orderId: "ord00002", ok: false, error: "Đơn đã bị hủy" },
          { orderId: "ord00003", ok: true },
        ],
      },
    } as never);
    render(
      <BulkShipSelectionProvider>
        <BulkShipBar orders={orders} />
        <SellerOrdersTable orders={orders} />
      </BulkShipSelectionProvider>,
    );
    fireEvent.click(
      screen.getByRole("checkbox", { name: "Chọn tất cả đơn có thể gửi" }),
    );
    fireEvent.click(screen.getByRole("button", { name: "Gửi hàng loạt" }));
    fireEvent.click(
      screen.getByRole("button", { name: "Xác nhận gửi hàng loạt" }),
    );

    await waitFor(() =>
      expect(screen.getByText("Đơn đã bị hủy")).toBeInTheDocument(),
    );
    expect(bulkShipOrdersAction).toHaveBeenCalledTimes(1);
    const sent = vi.mocked(bulkShipOrdersAction).mock.calls[0][0];
    expect(sent).toEqual(["ord00001", "ord00002", "ord00003"]);

    expect(
      screen.getByRole("checkbox", { name: "Chọn đơn #ord00002" }),
    ).toBeChecked();
    expect(
      screen.getByRole("checkbox", { name: "Chọn đơn #ord00001" }),
    ).not.toBeChecked();
    expect(
      screen.getByRole("checkbox", { name: "Chọn đơn #ord00003" }),
    ).not.toBeChecked();
    expect(screen.getByText("Đã chọn 1 đơn")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent("1 đơn chưa gửi được");
    expect(toast.error).not.toHaveBeenCalled();
  });
});

describe("BulkShipModal refusal", () => {
  it("keeps a refused send in the dialog, without a toast", async () => {
    vi.mocked(bulkShipOrdersAction).mockResolvedValue({
      ok: false,
      error: "Bạn không có quyền gửi hàng.",
    } as never);
    render(
      <BulkShipSelectionProvider>
        <BulkShipBar orders={[order("ord00001")]} />
        <SellerOrdersTable orders={[order("ord00001")]} />
      </BulkShipSelectionProvider>,
    );
    fireEvent.click(screen.getAllByLabelText("Chọn đơn #ord00001")[0]);
    fireEvent.click(screen.getByRole("button", { name: "Gửi hàng loạt" }));
    fireEvent.click(
      screen.getByRole("button", { name: "Xác nhận gửi hàng loạt" }),
    );
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Bạn không có quyền gửi hàng.",
      ),
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Bạn không có quyền gửi hàng.",
    );
    expect(toast.error).not.toHaveBeenCalled();
  });
});

describe("BulkShipModal dialog", () => {
  it("lists the chosen orders and has no field", () => {
    const orders = [order("ord00001"), order("ord00002")];
    render(
      <BulkShipSelectionProvider>
        <BulkShipBar orders={orders} />
        <SellerOrdersTable orders={orders} />
      </BulkShipSelectionProvider>,
    );
    fireEvent.click(screen.getAllByLabelText("Chọn đơn #ord00002")[0]);
    fireEvent.click(screen.getByRole("button", { name: "Gửi hàng loạt" }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).queryByRole("textbox")).toBeNull();
    const list = within(dialog).getByRole("list", { name: "Các đơn sẽ gửi" });
    expect(
      within(list)
        .getAllByRole("listitem")
        .map((li) => li.textContent),
    ).toEqual(["#ord00002 · Khach ord00002"]);
  });
});

describe("bulk shipping accessibility", () => {
  it("selected orders and the open dialog have no axe violations", async () => {
    const orders = [order("ord00001"), order("ord00002")];
    render(
      <BulkShipSelectionProvider>
        <BulkShipBar orders={orders} />
        <SellerOrdersTable orders={orders} />
      </BulkShipSelectionProvider>,
    );
    fireEvent.click(screen.getAllByLabelText("Chọn đơn #ord00001")[0]);
    expect(await violations(document.body)).toEqual([]);
    fireEvent.click(screen.getByRole("button", { name: "Gửi hàng loạt" }));
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
  });
});
