import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { OrderControls } from "./OrderControls";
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

describe("the controls of one order", () => {
  it("hands over with one button and no field", async () => {
    open();
    expect(screen.queryByRole("textbox")).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
    fireEvent.click(button());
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

  it("two clicks hand over once", async () => {
    open();
    const hand = button();
    fireEvent.click(hand);
    fireEvent.click(hand);
    await waitFor(() => expect(hand).not.toBeDisabled());
    expect(handOverOrderAction).toHaveBeenCalledTimes(1);
  });
});
