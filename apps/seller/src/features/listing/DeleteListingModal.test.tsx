import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { DeleteListingModal } from "./DeleteListingModal";
import { deleteListingAction } from "./actions";

vi.mock("./actions", () => ({ deleteListingAction: vi.fn() }));
const toastSuccess = vi.fn();
const toastError = vi.fn();
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: toastError }),
}));

function open() {
  render(<DeleteListingModal id="l1" title="Áo thun" />);
  fireEvent.click(screen.getByRole("button", { name: "Xóa Áo thun" }));
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.spyOn(window, "confirm");
});

describe("DeleteListingModal", () => {
  it("asks for confirmation, focused on Cancel, and deletes nothing yet", () => {
    open();
    const dialog = screen.getByRole("dialog");
    expect(dialog).toHaveAccessibleName('Xóa "Áo thun"?');
    expect(screen.getByText("Hành động này không thể hoàn tác.")).toBeVisible();
    expect(screen.getByRole("button", { name: "Hủy" })).toHaveFocus();
    expect(deleteListingAction).not.toHaveBeenCalled();
    expect(window.confirm).not.toHaveBeenCalled();
  });

  it("shows pending then closes with a success toast", async () => {
    let resolve: (v: { ok: true }) => void = () => {};
    vi.mocked(deleteListingAction).mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    open();
    fireEvent.click(screen.getByRole("button", { name: "Xóa sản phẩm" }));

    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: "Xóa sản phẩm" }),
      ).toBeDisabled(),
    );
    expect(
      screen.getByRole("button", { name: "Xóa sản phẩm" }),
    ).toHaveAttribute("aria-busy", "true");
    expect(screen.getByRole("button", { name: "Hủy" })).toBeDisabled();
    expect(deleteListingAction).toHaveBeenCalledWith("l1");

    resolve({ ok: true });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(toastSuccess).toHaveBeenCalledWith("Đã xóa sản phẩm");
  });

  it("keeps the Modal open with an Alert and error toast on failure", async () => {
    vi.mocked(deleteListingAction).mockResolvedValue({
      ok: false,
      error: "Không xóa được",
    });
    open();
    fireEvent.click(screen.getByRole("button", { name: "Xóa sản phẩm" }));

    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("Không xóa được"),
    );
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    expect(toastError).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "Xóa sản phẩm" })).toBeEnabled();
  });

  it("Cancel closes without deleting", () => {
    open();
    fireEvent.click(screen.getByRole("button", { name: "Hủy" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(deleteListingAction).not.toHaveBeenCalled();
  });
});
