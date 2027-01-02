import { act, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

import { PaymentSimulator } from "./PaymentSimulator";
import { completeMockPaymentAction } from "./actions";

const toast = vi.hoisted(() => ({ success: vi.fn(), error: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
const router = vi.hoisted(() => ({ refresh: vi.fn(), push: vi.fn() }));
vi.mock("next/navigation", () => ({
  unstable_rethrow: () => {},
  useRouter: () => router,
}));
vi.mock("./actions", () => ({ completeMockPaymentAction: vi.fn() }));

const RETURN = "/checkout/pay/return?attempt=a1";
const button = (name: string) => screen.getByRole("button", { name });

beforeEach(() => vi.clearAllMocks());

describe("PaymentSimulator", () => {
  it("disables both buttons while pending and loads only the pressed one", async () => {
    const user = setupUser();
    let finish!: (v: { ok: true; next: string }) => void;
    vi.mocked(completeMockPaymentAction).mockReturnValue(
      new Promise((resolve) => {
        finish = resolve;
      }),
    );
    render(<PaymentSimulator attemptId="a1" />);
    await user.click(button("Thanh toán thành công"));
    expect(button("Thanh toán thành công")).toBeDisabled();
    expect(button("Thanh toán thất bại")).toBeDisabled();
    expect(button("Thanh toán thành công")).toHaveAttribute(
      "aria-busy",
      "true",
    );
    expect(button("Thanh toán thất bại")).not.toHaveAttribute("aria-busy");
    await user.click(button("Thanh toán thất bại"));
    expect(completeMockPaymentAction).toHaveBeenCalledTimes(1);
    await act(async () => finish({ ok: true, next: RETURN }));
    expect(router.push).toHaveBeenCalledWith(RETURN);
  });

  it.each([
    ["Thanh toán thành công", true],
    ["Thanh toán thất bại", false],
  ])("%s goes to the result page", async (name, success) => {
    const user = setupUser();
    vi.mocked(completeMockPaymentAction).mockResolvedValue({
      ok: true,
      next: RETURN,
    });
    render(<PaymentSimulator attemptId="a1" />);
    await user.click(button(name));
    expect(completeMockPaymentAction).toHaveBeenCalledWith("a1", success);
    expect(router.push).toHaveBeenCalledWith(RETURN);
  });

  it("stays on the page and can be pressed again when the call fails", async () => {
    const user = setupUser();
    vi.mocked(completeMockPaymentAction).mockResolvedValueOnce({
      ok: false,
      error: "Lỗi",
    });
    render(<PaymentSimulator attemptId="a1" />);
    await user.click(button("Thanh toán thành công"));
    expect(screen.getByText("Lỗi")).toBeInTheDocument();
    vi.mocked(completeMockPaymentAction).mockRejectedValueOnce(new Error("x"));
    await user.click(button("Thanh toán thành công"));
    expect(screen.getByRole("alert")).not.toHaveTextContent("Lỗi");
    expect(router.push).not.toHaveBeenCalled();
    expect(button("Thanh toán thành công")).toBeEnabled();
  });
});
