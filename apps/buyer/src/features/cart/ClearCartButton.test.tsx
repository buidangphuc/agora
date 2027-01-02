import { act, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

import { ClearCartButton } from "./ClearCartButton";
import { clearCartAction } from "./actions";

const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
  showToast: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
vi.mock("./actions", () => ({ clearCartAction: vi.fn() }));

beforeEach(() => vi.clearAllMocks());

async function ask() {
  const user = setupUser();
  render(<ClearCartButton />);
  await user.click(screen.getByRole("button", { name: "Xóa tất cả" }));
  const dialog = screen.getByRole("dialog", { name: "Xóa tất cả sản phẩm?" });
  return { user, dialog };
}

describe("ClearCartButton", () => {
  it("asks in a dialog, is busy while pending, then toasts and closes", async () => {
    let resolve!: (v: { ok: true }) => void;
    const pending = new Promise<{ ok: true }>((r) => {
      resolve = r;
    });
    vi.mocked(clearCartAction).mockReturnValue(pending);
    const { user, dialog } = await ask();
    expect(clearCartAction).not.toHaveBeenCalled();

    const confirm = within(dialog).getByRole("button", {
      name: "Xóa giỏ hàng",
    });
    await user.click(confirm);
    expect(confirm).toBeDisabled();
    expect(confirm).toHaveAttribute("aria-busy", "true");

    await act(async () => {
      resolve({ ok: true });
      await pending;
    });
    expect(toast.info).toHaveBeenCalledWith("Đã làm trống giỏ hàng.");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("does nothing when the confirmation is declined", async () => {
    const { user, dialog } = await ask();
    await user.click(within(dialog).getByRole("button", { name: "Hủy" }));
    expect(clearCartAction).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("keeps the dialog with the error on failure", async () => {
    vi.mocked(clearCartAction).mockResolvedValue({ ok: false, error: "lỗi" });
    const { user, dialog } = await ask();
    await user.click(
      within(dialog).getByRole("button", { name: "Xóa giỏ hàng" }),
    );
    expect(within(dialog).getByRole("alert")).toHaveTextContent("lỗi");
    expect(toast.error).not.toHaveBeenCalled();
  });
});
