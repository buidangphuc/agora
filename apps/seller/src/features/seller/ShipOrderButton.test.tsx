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

describe("ShipOrderButton (row action)", () => {
  it("ships directly, pending then success toast, without inventing a tracking number", async () => {
    let resolve: (v: unknown) => void = () => {};
    vi.mocked(shipOrderAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }) as never,
    );
    render(<ShipOrderButton orderId="o1" />);
    const button = () =>
      screen.getByRole("button", { name: "Giao cho Chuồn Chuồn" });
    fireEvent.click(button());

    await waitFor(() => expect(button()).toBeDisabled());
    expect(shipOrderAction).toHaveBeenCalledWith("o1");
    resolve({ ok: true, data: { trackingNumber: "CC1" } });
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Đã giao cho Chuồn Chuồn. Mã vận đơn: CC1",
      ),
    );
    expect(button()).toBeEnabled();
  });

  it("asks for no code and shows the one that was made", async () => {
    vi.mocked(shipOrderAction).mockResolvedValue({
      ok: true,
      data: { trackingNumber: "CC2" },
    });
    render(<ShipOrderButton orderId="o1" withConfirm />);
    expect(screen.queryByRole("textbox")).toBeNull();
    fireEvent.click(
      screen.getByRole("button", { name: "Giao cho Chuồn Chuồn" }),
    );
    expect(screen.getByRole("dialog")).toHaveTextContent(
      "Giao đơn cho Chuồn Chuồn?",
    );
    expect(screen.queryByRole("textbox")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận bàn giao" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Đã giao cho Chuồn Chuồn. Mã vận đơn: CC2",
      ),
    );
  });

  it("two clicks ship once", async () => {
    vi.mocked(shipOrderAction).mockReturnValue(new Promise(() => {}) as never);
    render(<ShipOrderButton orderId="o1" />);
    const button = screen.getByRole("button", { name: "Giao cho Chuồn Chuồn" });
    fireEvent.click(button);
    fireEvent.click(button);
    await waitFor(() => expect(button).toBeDisabled());
    expect(shipOrderAction).toHaveBeenCalledTimes(1);
  });

  it("reports a failure with an error toast", async () => {
    vi.mocked(shipOrderAction).mockResolvedValue({
      ok: false,
      error: "Trạng thái không hợp lệ",
    });
    render(<ShipOrderButton orderId="o1" />);
    fireEvent.click(
      screen.getByRole("button", { name: "Giao cho Chuồn Chuồn" }),
    );
    await waitFor(() =>
      expect(toastError).toHaveBeenCalledWith("Trạng thái không hợp lệ"),
    );
  });
});

describe("ShipOrderButton (confirm Modal)", () => {
  function open() {
    render(<ShipOrderButton orderId="o1" variant="primary" withConfirm />);
    fireEvent.click(
      screen.getByRole("button", { name: "Giao cho Chuồn Chuồn" }),
    );
  }

  it("asks first and sends nothing until confirmed", () => {
    open();
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(shipOrderAction).not.toHaveBeenCalled();
  });

  it("confirms, then closes with a toast", async () => {
    vi.mocked(shipOrderAction).mockResolvedValue({
      ok: true,
      data: { trackingNumber: "CC3" },
    });
    open();
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận bàn giao" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(shipOrderAction).toHaveBeenCalledWith("o1");
    expect(toastSuccess).toHaveBeenCalledWith(
      "Đã giao cho Chuồn Chuồn. Mã vận đơn: CC3",
    );
  });

  it("a failure keeps the Modal open with an Alert and toast", async () => {
    vi.mocked(shipOrderAction).mockResolvedValue({
      ok: false,
      error: "Đơn đã được giao",
    });
    open();
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận bàn giao" }));
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Đơn đã được giao"),
    );
    expect(toastError).toHaveBeenCalledWith("Đơn đã được giao");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Xác nhận bàn giao" }),
    ).toBeEnabled();
  });
});
