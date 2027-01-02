import { shipOrderAction } from "@/features/order/actions";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { ShipOrderButton } from "./ShipOrderButton";

vi.mock("@/features/order/actions", () => ({
  shipOrderAction: vi.fn(),
}));
const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: toastError }),
}));

beforeEach(() => vi.clearAllMocks());

const FAILED = "Chưa nhận được kết quả. Vui lòng thử lại.";

const trigger = () =>
  screen.getByRole("button", { name: "Giao cho Chuồn Chuồn" });
const confirm = () => screen.getByRole("button", { name: "Xác nhận bàn giao" });

function open() {
  render(<ShipOrderButton orderId="o1234567-aaaa" />);
  fireEvent.click(trigger());
}

describe("ShipOrderButton", () => {
  it("asks first and sends nothing until confirmed", () => {
    open();
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Giao đơn cho Chuồn Chuồn?",
    );
    expect(screen.getByRole("dialog")).toHaveTextContent("Đơn #o1234567");
    expect(shipOrderAction).not.toHaveBeenCalled();
  });

  it("confirms, then closes with a toast", async () => {
    vi.mocked(shipOrderAction).mockResolvedValue({
      ok: true,
      data: { trackingNumber: "CC3" },
    });
    open();
    fireEvent.click(confirm());
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(shipOrderAction).toHaveBeenCalledWith("o1234567-aaaa");
    expect(toastSuccess).toHaveBeenCalledWith(
      "Đã giao cho Chuồn Chuồn. Mã vận đơn: CC3",
    );
  });

  it("asks for no code and shows the one that was made", async () => {
    vi.mocked(shipOrderAction).mockResolvedValue({
      ok: true,
      data: { trackingNumber: "CC2" },
    });
    open();
    expect(screen.queryByRole("textbox")).toBeNull();
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Đã giao cho Chuồn Chuồn. Mã vận đơn: CC2",
      ),
    );
  });

  it("two clicks ship once", async () => {
    vi.mocked(shipOrderAction).mockReturnValue(new Promise(() => {}) as never);
    open();
    const button = confirm();
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(button).toBeDisabled());
    expect(shipOrderAction).toHaveBeenCalledTimes(1);
  });

  it("a failure keeps the Modal open with an Alert and no toast", async () => {
    vi.mocked(shipOrderAction).mockResolvedValue({
      ok: false,
      error: "Đơn đã được giao",
    });
    open();
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Đơn đã được giao"),
    );
    expect(toastError).not.toHaveBeenCalled();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(confirm()).toBeEnabled();
  });

  it("a call that throws is a failure in the Modal", async () => {
    vi.mocked(shipOrderAction).mockRejectedValue(new Error("network"));
    open();
    fireEvent.click(confirm());
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent(FAILED),
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });
});
