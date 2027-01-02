import { render, screen, waitFor, within } from "@testing-library/react";
import React, { useState } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

import { ConfirmReceiptButton } from "./ConfirmReceiptButton";
import { confirmReceiptAction } from "./actions";

vi.mock("./actions", () => ({ confirmReceiptAction: vi.fn() }));
const refresh = vi.fn();
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), refresh }),
}));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const CONFIRM = "Đã nhận đủ hàng";

beforeEach(() => vi.clearAllMocks());

describe("ConfirmReceiptButton", () => {
  it("Order lifecycle: confirming receipt calls the server and completes the order - confirm calls ConfirmReceipt and revalidates", async () => {
    vi.mocked(confirmReceiptAction).mockResolvedValue({
      ok: true,
      data: undefined,
    } as never);
    render(<ConfirmReceiptButton orderId="o1" />);
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Đã nhận được hàng" }));
    expect(
      screen.getByRole("dialog", { name: "Xác nhận nhận hàng" }),
    ).toBeInTheDocument();
    expect(confirmReceiptAction).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: CONFIRM }));
    await waitFor(() => expect(toast.success).toHaveBeenCalled());
    expect(confirmReceiptAction).toHaveBeenCalledTimes(1);
    expect(confirmReceiptAction).toHaveBeenCalledWith("o1");
    expect(toast.success).toHaveBeenCalledWith("Đã xác nhận nhận hàng.");
    expect(toast.error).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: CONFIRM })).toBeNull(),
    );
  });

  it("Order lifecycle: leaving the dialog sends nothing - cancelling the dialog sends nothing", async () => {
    render(<ConfirmReceiptButton orderId="o1" />);
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Đã nhận được hàng" }));
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    expect(screen.queryByRole("button", { name: CONFIRM })).toBeNull();

    await user.click(screen.getByRole("button", { name: "Đã nhận được hàng" }));
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("button", { name: CONFIRM })).toBeNull();

    expect(confirmReceiptAction).not.toHaveBeenCalled();
    expect(refresh).not.toHaveBeenCalled();
    expect(toast.success).not.toHaveBeenCalled();
    expect(toast.error).not.toHaveBeenCalled();
  });

  it("Order lifecycle: a refused confirm shows the server error - keeps the dialog with the action error", async () => {
    vi.mocked(confirmReceiptAction).mockResolvedValue({
      ok: false,
      error: "Đơn hàng đã được hoàn thành.",
    });
    render(<ConfirmReceiptButton orderId="o1" />);
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Đã nhận được hàng" }));
    await user.click(screen.getByRole("button", { name: CONFIRM }));
    expect(
      await within(screen.getByRole("dialog")).findByRole("alert"),
    ).toHaveTextContent("Đơn hàng đã được hoàn thành.");
    expect(toast.success).not.toHaveBeenCalled();
  });

  it("keeps a refusal readable and reads the order again only when the dialog is left", async () => {
    vi.mocked(confirmReceiptAction).mockResolvedValue({
      ok: false,
      error: "Đơn hàng đã được hoàn thành.",
    });
    function Page() {
      const [receivable, setReceivable] = useState(true);
      refresh.mockImplementation(() => setReceivable(false));
      return receivable ? <ConfirmReceiptButton orderId="o1" /> : <p>Xong</p>;
    }
    render(<Page />);
    const user = setupUser();
    await user.click(screen.getByRole("button", { name: "Đã nhận được hàng" }));
    await user.click(screen.getByRole("button", { name: CONFIRM }));
    await within(screen.getByRole("dialog")).findByRole("alert");
    expect(refresh).not.toHaveBeenCalled();

    await user.click(screen.getByRole("button", { name: "Hủy" }));
    expect(refresh).toHaveBeenCalledTimes(1);
    expect(screen.getByText("Xong")).toBeInTheDocument();
  });
});
