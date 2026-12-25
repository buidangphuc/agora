import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { setupUser } from "@/test/user";

const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
vi.mock("./actions", () => ({ updateProfileAction: vi.fn() }));

import { ProfileBlock } from "./ProfileBlock";
import { updateProfileAction } from "./actions";

const SAVE = { name: "Lưu tên hiển thị" };

beforeEach(() => vi.clearAllMocks());

describe("ProfileBlock", () => {
  it("saves the display name and reports a refusal at the field", async () => {
    const user = setupUser();
    render(<ProfileBlock phone="+84912345678" displayName="An" />);
    expect(screen.getByText("0912345678")).toBeVisible();
    const name = screen.getByLabelText(/Tên hiển thị/);
    expect(name).toHaveValue("An");

    vi.mocked(updateProfileAction).mockResolvedValueOnce({ ok: true });
    await user.clear(name);
    await user.type(name, "Bình");
    await user.click(screen.getByRole("button", SAVE));
    expect(updateProfileAction).toHaveBeenCalledWith("Bình");
    expect(toast.success).toHaveBeenCalledWith("Đã lưu tên hiển thị.");

    vi.mocked(updateProfileAction).mockResolvedValueOnce({
      ok: false,
      error: "Tên không hợp lệ.",
    });
    await user.click(screen.getByRole("button", SAVE));
    expect(await screen.findByText("Tên không hợp lệ.")).toBeVisible();
    expect(name).toHaveAttribute("aria-invalid", "true");
    expect(name).toHaveValue("Bình");
  });

  it("refuses 41 characters without a request", async () => {
    const user = setupUser();
    render(<ProfileBlock phone="" displayName="" />);
    await user.type(screen.getByLabelText(/Tên hiển thị/), "a".repeat(41));
    await user.click(screen.getByRole("button", SAVE));
    expect(screen.getByText(/tối đa 40 ký tự/)).toBeVisible();
    expect(updateProfileAction).not.toHaveBeenCalled();
  });
});
