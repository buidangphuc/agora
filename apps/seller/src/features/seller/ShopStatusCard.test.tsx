import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const close = vi.hoisted(() => vi.fn());
const reopen = vi.hoisted(() => vi.fn());
vi.mock("./actions", () => ({
  closeShopAction: close,
  reopenShopAction: reopen,
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

import { ShopStatusCard } from "./ShopStatusCard";

const button = (name: string) => screen.queryByRole("button", { name });
const press = (name: string) =>
  fireEvent.click(screen.getByRole("button", { name }));

beforeEach(() => {
  vi.clearAllMocks();
  close.mockResolvedValue({
    ok: true,
    data: { status: "closed", suspendReason: "" },
  });
  reopen.mockResolvedValue({
    ok: true,
    data: { status: "active", suspendReason: "" },
  });
});

describe("ShopStatusCard", () => {
  it("closes after a confirmation and reopens", async () => {
    render(<ShopStatusCard shopId="sh1" status="active" suspendReason="" />);
    press("Tạm đóng cửa hàng");
    expect(screen.getByRole("dialog").textContent).toContain(
      "đơn đang mở vẫn phải xử lý",
    );
    press("Hủy");
    expect(close).not.toHaveBeenCalled();

    press("Tạm đóng cửa hàng");
    press("Xác nhận đóng");
    await waitFor(() => expect(button("Mở lại cửa hàng")).toBeTruthy());
    expect(close).toHaveBeenCalledTimes(1);
    expect(close).toHaveBeenCalledWith("sh1");
    expect(screen.getByText("Đã đóng")).toBeTruthy();

    press("Mở lại cửa hàng");
    await waitFor(() => expect(button("Tạm đóng cửa hàng")).toBeTruthy());
    expect(reopen).toHaveBeenCalledTimes(1);
    expect(screen.getByText("Đang bán")).toBeTruthy();
  });

  it("shows a suspension with its reason", () => {
    render(
      <ShopStatusCard
        shopId="sh1"
        status="suspended"
        suspendReason="Bán hàng cấm"
      />,
    );
    expect(screen.getByText("Cửa hàng đang bị tạm dừng")).toBeTruthy();
    expect(document.body.textContent).toContain("Bán hàng cấm");
    expect(document.body.textContent).toContain("không gỡ được lệnh tạm dừng");
    expect(screen.queryAllByRole("button")).toHaveLength(0);
  });

  it("keeps the status and says so when a call fails", async () => {
    close.mockResolvedValue({ ok: false, error: "Chưa tạm đóng được." });
    render(<ShopStatusCard shopId="sh1" status="active" suspendReason="" />);
    press("Tạm đóng cửa hàng");
    press("Xác nhận đóng");
    await waitFor(() =>
      expect(screen.getByRole("dialog").textContent).toContain(
        "Chưa tạm đóng được.",
      ),
    );
    press("Hủy");
    expect(button("Tạm đóng cửa hàng")).toBeTruthy();
  });
});
