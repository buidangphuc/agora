import {
  Order,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { mapOrder } from "@fe-platform/contract/views/orders";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { OrderControls } from "./OrderControls";
import { OrderDetailView } from "./OrderDetailView";
import { handOverOrderAction } from "./actions";

vi.mock("./actions", () => ({
  handOverOrderAction: vi.fn(),
  forceCancelAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const open = () =>
  render(
    <OrderControls orderId="o-1" canShip canCancel={false} shipped={false} />,
  );
const button = () =>
  screen.getByRole("button", { name: "Bàn giao vận chuyển" });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(handOverOrderAction).mockResolvedValue({
    ok: true,
    data: { message: "Đã bàn giao. Mã vận đơn: AGR1." },
  });
});
afterEach(cleanup);

const askToCancel = (status: OrderStatus, shippedAt = "") => {
  render(
    <OrderDetailView
      order={{ ...mapOrder(new Order({ id: "o-1", status })), shippedAt }}
      steps={[]}
      undos={null}
      canEdit={false}
      canForceCancel
      canDecide={false}
      canRetry={false}
      canCloseHold={false}
      linkPayment={false}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "Buộc hủy đơn" }));
};

describe("the controls of one order", () => {
  it("hands over with one button and no field", async () => {
    open();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
    fireEvent.click(button());
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận bàn giao" }));
    expect(
      await screen.findByText("Đã bàn giao. Mã vận đơn: AGR1."),
    ).toBeInTheDocument();
    expect(handOverOrderAction).toHaveBeenCalledWith("o-1");
  });

  it("offers no completion", () => {
    open();
    expect(
      screen.queryByRole("button", { name: "Đánh dấu hoàn thành" }),
    ).toBeNull();
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });

  it("warns about the parcel before cancelling a hanging order", () => {
    const fifteenDaysAgo = new Date(Date.now() - 15 * 86_400_000);
    askToCancel(OrderStatus.SHIPPED, fifteenDaysAgo.toISOString());
    expect(
      screen.getByText(/Chỉ hủy khi đơn không có kiện/),
    ).toBeInTheDocument();
    expect(screen.queryByText(/tồn kho được hoàn trả/)).toBeNull();
  });

  it("promises the stock back before cancelling an unshipped order", () => {
    askToCancel(OrderStatus.PAID);
    expect(screen.getByText(/tồn kho được hoàn trả/)).toBeInTheDocument();
    expect(screen.queryByText(/Chỉ hủy khi đơn không có kiện/)).toBeNull();
  });

  it("two clicks hand over once", async () => {
    open();
    fireEvent.click(button());
    const confirm = screen.getByRole("button", { name: "Xác nhận bàn giao" });
    fireEvent.click(confirm);
    fireEvent.click(confirm);
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(handOverOrderAction).toHaveBeenCalledTimes(1);
  });
});
