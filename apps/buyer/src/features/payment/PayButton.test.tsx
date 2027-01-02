import { render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

import { PayButton } from "./PayButton";
import { startPaymentAction } from "./actions";

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
const router = vi.hoisted(() => ({ refresh: vi.fn(), push: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => router }));
vi.mock("./actions", () => ({
  startPaymentAction: vi.fn(),
  readAttemptAction: vi.fn(),
}));

async function press() {
  const user = setupUser();
  render(<PayButton orderId="o1" orderIds={["o1", "o2"]} />);
  await user.click(screen.getByRole("button", { name: "Thanh toán" }));
}

beforeEach(() => vi.clearAllMocks());
afterEach(() => vi.unstubAllGlobals());

describe("PayButton", () => {
  it("starts one payment for every order and follows a page of the shop", async () => {
    vi.mocked(startPaymentAction).mockResolvedValue({
      ok: true,
      next: "/checkout/pay/mock/a1",
    });
    await press();
    expect(startPaymentAction).toHaveBeenCalledWith(["o1", "o2"]);
    expect(router.push).toHaveBeenCalledWith("/checkout/pay/mock/a1");
  });

  it("leaves the shop for a page of the provider", async () => {
    const assign = vi.fn();
    vi.stubGlobal("location", { ...window.location, assign });
    vi.mocked(startPaymentAction).mockResolvedValue({
      ok: true,
      next: "https://pay.example/a1",
    });
    await press();
    expect(assign).toHaveBeenCalledWith("https://pay.example/a1");
    expect(router.push).not.toHaveBeenCalled();
  });

  it("shows the paid result when nothing is left to pay", async () => {
    vi.mocked(startPaymentAction).mockResolvedValue({ ok: true, paid: true });
    await press();
    expect(
      screen.getByRole("heading", { name: "Thanh toán thành công" }),
    ).toBeInTheDocument();
  });

  it("shows a refused payment method with a link to the order", async () => {
    vi.mocked(startPaymentAction).mockResolvedValue({
      ok: false,
      refused: true,
      error: "Phương thức thanh toán của đơn hàng hiện không khả dụng.",
    });
    await press();
    expect(
      screen.getByText(
        "Phương thức thanh toán của đơn hàng hiện không khả dụng.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Xem đơn hàng" })).toHaveAttribute(
      "href",
      "/account/orders/o1",
    );
    expect(screen.queryByRole("button", { name: "Thanh toán" })).toBeNull();
  });

  it("refreshes the page after any other failure, so that an expired order shows", async () => {
    vi.mocked(startPaymentAction).mockResolvedValue({
      ok: false,
      error: "Lỗi",
    });
    await press();
    expect(screen.getByText("Lỗi")).toBeInTheDocument();
    expect(router.refresh).toHaveBeenCalledTimes(1);
    expect(screen.getByRole("button", { name: "Thanh toán" })).toBeEnabled();
  });
});
