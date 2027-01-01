import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { SellerNavDrawer } from "./SellerNavDrawer";
import { SIDEBAR_STORAGE_KEY, SellerSidebar } from "./SellerSidebar";

let pathname = "/seller";
vi.mock("next/navigation", () => ({
  usePathname: () => pathname,
  redirect: vi.fn(),
  notFound: vi.fn(),
}));

vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));

const shop = { sellerId: "seller-123456", name: "Cửa hàng Hoa Mai" };

beforeEach(() => {
  pathname = "/seller";
  window.localStorage.clear();
});

describe("SellerSidebar", () => {
  it("collapses to 64px, keeps accessible link names and remembers the choice", () => {
    render(<SellerSidebar shop={shop} />);
    const aside = screen.getByRole("complementary");
    expect(aside).toHaveClass("w-64");

    fireEvent.click(screen.getByRole("button", { name: "Thu gọn thanh bên" }));
    expect(aside).toHaveClass("w-16");
    expect(aside).toHaveAttribute("data-collapsed", "true");
    // The label is visually hidden, not removed: the link keeps its name.
    expect(
      screen.getByRole("link", { name: "Quản lý đơn hàng" }),
    ).toHaveAttribute("href", "/seller/orders");
    expect(window.localStorage.getItem(SIDEBAR_STORAGE_KEY)).toBe("1");

    fireEvent.click(screen.getByRole("button", { name: "Mở rộng thanh bên" }));
    expect(aside).toHaveClass("w-64");
  });

  it("starts collapsed when the stored preference says so", () => {
    window.localStorage.setItem(SIDEBAR_STORAGE_KEY, "1");
    render(<SellerSidebar shop={shop} />);
    expect(screen.getByRole("complementary")).toHaveClass("w-16");
  });

  it("marks only the current route with aria-current=page", () => {
    pathname = "/seller/wallet";
    render(<SellerSidebar shop={shop} />);
    const current = screen
      .getAllByRole("link")
      .filter((a) => a.getAttribute("aria-current") === "page");
    expect(current).toHaveLength(1);
    expect(current[0]).toHaveTextContent("Ví người bán");
  });

  it("treats the edit route as part of the product list", () => {
    pathname = "/seller/abc/edit";
    render(<SellerSidebar shop={shop} />);
    expect(
      screen.getByRole("link", { name: "Tất cả sản phẩm" }),
    ).toHaveAttribute("aria-current", "page");
  });

  it("shows the shop name from props", () => {
    render(<SellerSidebar shop={shop} />);
    expect(screen.getByTestId("seller-shop-name")).toHaveTextContent(
      "Cửa hàng Hoa Mai",
    );
  });
});

describe("seller print layout", () => {
  it("hides the sidebar and the mobile top bar when printing", () => {
    render(<SellerSidebar shop={shop} />);
    render(<SellerNavDrawer shop={shop} />);
    expect(screen.getByRole("complementary")).toHaveClass("print:hidden");
    expect(
      screen
        .getByRole("button", { name: "Mở menu người bán" })
        .closest(".print\\:hidden"),
    ).not.toBeNull();
  });
});

describe("SellerNavDrawer", () => {
  it("replaces the sidebar below the md breakpoint only", () => {
    render(<SellerSidebar shop={shop} />);
    render(<SellerNavDrawer shop={shop} />);
    expect(screen.getByRole("complementary")).toHaveClass("hidden", "md:block");
    const bar = screen
      .getByRole("button", { name: "Mở menu người bán" })
      .closest(".md\\:hidden");
    expect(bar).not.toBeNull();
    expect(bar).not.toHaveClass("hidden");
  });

  it("opens the navigation in a dialog and closes it on navigation", () => {
    const { rerender } = render(<SellerNavDrawer shop={shop} />);
    expect(screen.queryByRole("dialog")).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "Mở menu người bán" }));
    const dialog = screen.getByRole("dialog");
    // jsdom cannot navigate; swallow the default so only React's handler runs.
    document.addEventListener("click", (e) => e.preventDefault(), {
      once: true,
    });
    fireEvent.click(
      within(dialog).getByRole("link", { name: "Quản lý đơn hàng" }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();

    // Reopen, then a route change (pathname) also closes it.
    fireEvent.click(screen.getByRole("button", { name: "Mở menu người bán" }));
    expect(screen.getByRole("dialog")).toBeInTheDocument();
    pathname = "/seller/orders";
    rerender(<SellerNavDrawer shop={shop} />);
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("closes on Escape", () => {
    render(<SellerNavDrawer shop={shop} />);
    fireEvent.click(screen.getByRole("button", { name: "Mở menu người bán" }));
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});

describe("seller logout", () => {
  it("submits the seller logout action from the sidebar, also when collapsed", () => {
    render(<SellerSidebar shop={shop} />);
    const button = screen.getByRole("button", { name: "Đăng xuất" });
    expect(button).toHaveAttribute("type", "submit");
    expect(button.closest("form")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Thu gọn thanh bên" }));
    expect(screen.getByRole("button", { name: "Đăng xuất" })).toBeVisible();
  });

  it("offers logout in the mobile drawer", () => {
    render(<SellerNavDrawer shop={shop} />);
    fireEvent.click(screen.getByRole("button", { name: "Mở menu người bán" }));
    expect(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Đăng xuất",
      }),
    ).toHaveAttribute("type", "submit");
  });
});

describe("seller-kyc-ui: Nav lists the verification page", () => {
  it("Nav lists the verification page: exactly one entry to /seller/verification", () => {
    render(<SellerSidebar shop={shop} />);
    const links = screen.getAllByRole("link", { name: "Xác minh danh tính" });
    expect(links).toHaveLength(1);
    expect(links[0]).toHaveAttribute("href", "/seller/verification");
  });

  it("Nav lists the verification page: marks it current on its route", () => {
    pathname = "/seller/verification";
    render(<SellerSidebar shop={shop} />);
    expect(
      screen.getByRole("link", { name: "Xác minh danh tính" }),
    ).toHaveAttribute("aria-current", "page");
  });
});

describe("seller inbox in the menu", () => {
  const inbox = () => screen.getByRole("link", { name: /^Thông báo/ });

  it("follows the orders and shows the unread count", () => {
    render(<SellerSidebar shop={shop} unread={2} />);
    const links = within(screen.getByRole("navigation")).getAllByRole("link");
    const orders = links.findIndex(
      (a) => a.textContent === "Quản lý đơn hàng",
    );
    expect(links[orders + 1]).toBe(inbox());
    expect(inbox()).toHaveAttribute("href", "/seller/notifications");
    expect(inbox()).toHaveAccessibleName("Thông báo 2 chưa đọc");
  });

  it.each([
    [0, "Thông báo"],
    [null, "Thông báo"],
    [99, "Thông báo 99 chưa đọc"],
    [100, "Thông báo 99+ chưa đọc"],
  ])("with %s unread the link reads %s", (unread, name) => {
    render(<SellerSidebar shop={shop} unread={unread} />);
    expect(inbox()).toHaveAccessibleName(name);
  });

  it("shows the count in the drawer and on a collapsed sidebar", () => {
    render(<SellerSidebar shop={shop} unread={3} />);
    fireEvent.click(screen.getByRole("button", { name: "Thu gọn thanh bên" }));
    expect(inbox()).toHaveTextContent("3");
    render(<SellerNavDrawer shop={shop} unread={3} />);
    fireEvent.click(screen.getByRole("button", { name: "Mở menu người bán" }));
    expect(
      within(screen.getByRole("dialog")).getByRole("link", {
        name: "Thông báo 3 chưa đọc",
      }),
    ).toBeInTheDocument();
  });
});
