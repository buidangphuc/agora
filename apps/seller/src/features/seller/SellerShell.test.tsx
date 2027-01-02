import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { WORK_NAV_COOKIE } from "@fe-platform/ui/adapters/workNavState";
import { SellerNav } from "./SellerNav";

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
  document.cookie = `${WORK_NAV_COOKIE}=; path=/; max-age=0`;
});

const current = () =>
  screen
    .getAllByRole("link")
    .filter((a) => a.getAttribute("aria-current") === "page")
    .map((a) => a.textContent);

const openMenu = () => {
  fireEvent.click(screen.getByRole("button", { name: "Mở menu" }));
  return screen.getByRole("dialog");
};

const fold = () =>
  fireEvent.click(screen.getByRole("button", { name: "Thu gọn menu" }));

describe("seller menu", () => {
  it("names its groups and gives each page one entry with its own title", () => {
    render(<SellerNav shop={shop} />);
    const groups = {
      "Bán hàng": [
        ["Quản lý đơn hàng", "/seller/orders"],
        ["Thông báo", "/seller/notifications"],
      ],
      "Sản phẩm": [
        ["Tất cả sản phẩm", "/seller/products"],
        ["Đăng sản phẩm mới", "/seller/new"],
        ["Combo sản phẩm", "/seller/bundles"],
      ],
      "Khuyến mãi": [
        ["Quảng cáo sản phẩm", "/seller/ads"],
        ["Marketing", "/seller/marketing"],
      ],
      "Tiền và báo cáo": [
        ["Ví người bán", "/seller/wallet"],
        ["Báo cáo doanh thu", "/seller/analytics"],
        ["Gói đăng ký", "/seller/plans"],
      ],
      "Gian hàng": [
        ["Hồ sơ gian hàng", "/seller/shop"],
        ["Xác minh người bán", "/seller/verification"],
        ["Chăm sóc khách hàng", "http://localhost:3000/chat"],
      ],
    };
    for (const [name, items] of Object.entries(groups)) {
      const links = within(screen.getByRole("list", { name })).getAllByRole(
        "link",
      );
      expect(links.map((a) => [a.textContent, a.getAttribute("href")])).toEqual(
        items,
      );
    }
    expect(
      screen.getByRole("link", { name: "Tổng quan gian hàng" }),
    ).toHaveAttribute("href", "/seller");
  });

  it("marks only the current route with aria-current=page", () => {
    pathname = "/seller/wallet";
    render(<SellerNav shop={shop} />);
    expect(current()).toEqual(["Ví người bán"]);
  });

  it.each(["/seller/abc/edit", "/seller/abc/reviews", "/seller/products"])(
    "treats %s as part of the product list",
    (path) => {
      pathname = path;
      render(<SellerNav shop={shop} />);
      expect(current()).toEqual(["Tất cả sản phẩm"]);
    },
  );

  it("folds, keeps accessible link names and remembers the choice in a cookie", () => {
    render(<SellerNav shop={shop} />);
    const aside = screen.getByRole("complementary");
    expect(aside).toHaveClass("w-sidebar");
    fold();
    expect(aside).toHaveClass("w-20");
    expect(
      screen.getByRole("link", { name: "Quản lý đơn hàng" }),
    ).toHaveAttribute("href", "/seller/orders");
    expect(document.cookie).toContain(`${WORK_NAV_COOKIE}=1`);
  });

  it("is drawn folded when the server says so", () => {
    render(<SellerNav shop={shop} defaultFolded />);
    expect(screen.getByRole("complementary")).toHaveClass("w-20");
  });

  it("stays in view while a long page scrolls", () => {
    render(<SellerNav shop={shop} />);
    expect(screen.getByRole("complementary")).toHaveClass(
      "sticky",
      "top-0",
      "h-screen",
    );
  });

  it("shows the shop name from props", () => {
    render(<SellerNav shop={shop} />);
    expect(screen.getByTestId("seller-shop-name")).toHaveTextContent(
      "Cửa hàng Hoa Mai",
    );
  });

  it("hides the sidebar and the mobile top bar when printing", () => {
    render(<SellerNav shop={shop} />);
    expect(screen.getByRole("complementary")).toHaveClass("print:hidden");
    expect(
      screen
        .getByRole("button", { name: "Mở menu" })
        .closest(".print\\:hidden"),
    ).not.toBeNull();
  });

  it("opens the navigation in a dialog and closes it on a link and on Escape", () => {
    render(<SellerNav shop={shop} />);
    expect(screen.queryByRole("dialog")).toBeNull();
    const dialog = openMenu();
    document.addEventListener("click", (e) => e.preventDefault(), {
      once: true,
    });
    fireEvent.click(
      within(dialog).getByRole("link", { name: "Quản lý đơn hàng" }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
    openMenu();
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("submits the seller logout action, also when folded", () => {
    render(<SellerNav shop={shop} />);
    const button = screen.getByRole("button", { name: "Đăng xuất" });
    expect(button).toHaveAttribute("type", "submit");
    expect(button.closest("form")).not.toBeNull();
    fold();
    expect(screen.getByRole("button", { name: "Đăng xuất" })).toHaveAttribute(
      "type",
      "submit",
    );
  });

  it("offers logout in the mobile drawer", () => {
    render(<SellerNav shop={shop} defaultFolded />);
    expect(
      within(openMenu()).getByRole("button", { name: "Đăng xuất" }),
    ).toHaveTextContent("Đăng xuất");
  });
});

describe("seller inbox in the menu", () => {
  const inbox = () => screen.getByRole("link", { name: /^Thông báo/ });

  it("follows the orders and shows the unread count", () => {
    render(<SellerNav shop={shop} unread={2} />);
    const links = within(screen.getByRole("navigation")).getAllByRole("link");
    const orders = links.findIndex((a) => a.textContent === "Quản lý đơn hàng");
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
    render(<SellerNav shop={shop} unread={unread} />);
    expect(inbox()).toHaveAccessibleName(name);
  });

  it("shows the count in the drawer and on a folded sidebar", () => {
    render(<SellerNav shop={shop} unread={3} />);
    fold();
    expect(inbox()).toHaveTextContent("3");
    expect(
      within(openMenu()).getByRole("link", { name: "Thông báo 3 chưa đọc" }),
    ).toBeInTheDocument();
  });
});
