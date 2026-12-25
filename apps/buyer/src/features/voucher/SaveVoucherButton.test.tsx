import { setupUser } from "@/test/user";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { SaveVoucherButton } from "./SaveVoucherButton";
import { saveVoucherAction, unsaveVoucherAction } from "./actions";

vi.mock("./actions", () => ({
  saveVoucherAction: vi.fn(),
  unsaveVoucherAction: vi.fn(),
}));

beforeEach(() => vi.clearAllMocks());

describe("SaveVoucherButton", () => {
  it("saves and removes the voucher and follows each answer", async () => {
    vi.mocked(saveVoucherAction).mockResolvedValue({ ok: true });
    vi.mocked(unsaveVoucherAction).mockResolvedValue({ ok: true });
    const user = setupUser();
    render(<SaveVoucherButton voucherId="v1" saved={false} />);
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    expect(saveVoucherAction).toHaveBeenCalledWith("v1");
    await user.click(await screen.findByRole("button", { name: "Đã lưu" }));
    expect(unsaveVoucherAction).toHaveBeenCalledWith("v1");
    expect(
      await screen.findByRole("button", { name: "Lưu" }),
    ).toBeInTheDocument();
    expect(saveVoucherAction).toHaveBeenCalledTimes(1);
  });

  it("a refused save shows the reason and keeps the button", async () => {
    vi.mocked(saveVoucherAction).mockResolvedValue({
      ok: false,
      error: "Không lưu được",
    });
    const user = setupUser();
    render(<SaveVoucherButton voucherId="v1" saved={false} />);
    await user.click(screen.getByRole("button", { name: "Lưu" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không lưu được",
    );
    expect(screen.getByRole("button", { name: "Lưu" })).toBeEnabled();
  });

  it("follows the page when another card changed the voucher", () => {
    const { rerender } = render(<SaveVoucherButton voucherId="v1" saved />);
    rerender(<SaveVoucherButton voucherId="v1" saved={false} />);
    expect(screen.getByRole("button", { name: "Lưu" })).toBeInTheDocument();
  });
});
