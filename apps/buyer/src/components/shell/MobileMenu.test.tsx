import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { MobileMenu } from "./MobileMenu";

vi.mock("next/navigation", () => ({ usePathname: () => "/" }));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));

async function openMenu(name?: string) {
  render(<MobileMenu userName={name} />);
  const trigger = screen.getByRole("button", { name: "Mở menu" });
  expect(trigger).toHaveClass("min-h-touch", "min-w-touch", "lg:hidden");
  await userEvent.setup().click(trigger);
  return within(screen.getByRole("dialog"));
}

describe("MobileMenu", () => {
  it("holds the rest of the header for a signed-in buyer", async () => {
    const menu = await openMenu("Buyer");
    for (const [name, href] of [
      ["Trang chủ", "/"],
      ["AI Assistant", "/assistant"],
      ["Thông Báo", "/notifications"],
      ["Kho Voucher", "/vouchers"],
      ["Đơn Mua", "/account/orders"],
      ["Đang Theo Dõi", "/account/following"],
      ["Mời bạn", "/account/referral"],
      ["Bảo Mật", "/account/security"],
      ["Quyền riêng tư", "/account/privacy"],
    ]) {
      expect(menu.getByRole("link", { name })).toHaveAttribute("href", href);
      expect(menu.getByRole("link", { name })).toHaveClass("min-h-touch");
    }
    expect(menu.getByRole("link", { name: "Kênh Người Bán" })).toBeVisible();
    expect(menu.getByRole("button", { name: "Đăng xuất" })).toHaveClass(
      "min-h-touch",
    );
  });

  it("offers a guest sign-up and sign-in, and no account links", async () => {
    const menu = await openMenu();
    expect(menu.getByRole("link", { name: "Đăng Ký" })).toHaveAttribute(
      "href",
      "/register",
    );
    expect(menu.getByRole("link", { name: "Đăng Nhập" })).toHaveAttribute(
      "href",
      "/login",
    );
    expect(menu.queryByRole("link", { name: "Đơn Mua" })).toBeNull();
    expect(menu.queryByRole("button", { name: "Đăng xuất" })).toBeNull();
  });

  it("closes when the buyer signs out on the page it is on", async () => {
    const user = userEvent.setup();
    const { rerender } = render(<MobileMenu userName="Buyer" />);
    await user.click(screen.getByRole("button", { name: "Mở menu" }));
    rerender(<MobileMenu />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("closes when a link is chosen", async () => {
    const menu = await openMenu();
    await userEvent.setup().click(menu.getByRole("link", { name: "Đăng Ký" }));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
