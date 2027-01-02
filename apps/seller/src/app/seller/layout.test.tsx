import { fireEvent, render, screen, within } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { SELLER_TERMS_VERSION } from "@/features/seller/domain/onboardingTerms";
import { getAccountName } from "@/lib/gateway/account";
import { listSellerOrders } from "@/lib/gateway/orders";
import { getPrincipal } from "@/lib/gateway/session";
import { batchGetShops } from "@/lib/gateway/shops";
import SellerLayout from "./layout";

vi.mock("next/navigation", () => ({
  usePathname: () => "/seller",
  redirect: vi.fn((url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  }),
  notFound: vi.fn(),
}));
const headerValues = vi.hoisted(() => ({ pathname: null as string | null }));
const cookieValues = vi.hoisted(() => new Map<string, string>());
vi.mock("next/headers", () => ({
  cookies: vi.fn(async () => ({
    get: (name: string) => {
      const value = cookieValues.get(name);
      return value === undefined ? undefined : { name, value };
    },
  })),
  headers: vi.fn(async () => {
    const h = new Headers();
    if (headerValues.pathname !== null)
      h.set("x-pathname", headerValues.pathname);
    return h;
  }),
}));
vi.mock("@/lib/gateway/orders", () => ({ listSellerOrders: vi.fn() }));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));
vi.mock("@/features/seller/onboarding", () => ({
  acceptSellerTerms: vi.fn(),
}));
vi.mock("@/lib/gateway/notification", () => ({
  getUnreadCount: vi.fn(async () => null),
}));
vi.mock("@/lib/gateway/account", () => ({ getAccountName: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  hasSellerAccess: (p: { scopes: string[] } | null) =>
    p?.scopes.includes("listing.write") ?? false,
}));
vi.mock("@/lib/gateway/shops", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/gateway/shops")>()),
  batchGetShops: vi.fn(),
}));

const seller = {
  id: "zxcvbn123456",
  name: "Seller",
  scopes: ["listing.write"],
};

async function renderLayout() {
  render(await SellerLayout({ children: <p>page body</p> }));
}

beforeEach(() => {
  vi.clearAllMocks();
  headerValues.pathname = null;
  cookieValues.clear();
  vi.mocked(getPrincipal).mockReturnValue(seller);
  vi.mocked(batchGetShops).mockResolvedValue(new Map());
  vi.mocked(getAccountName).mockResolvedValue("");
});

describe("SellerLayout shop name", () => {
  it("fills the shop name from the display name of the account", async () => {
    vi.mocked(getPrincipal).mockReturnValue({ ...seller, scopes: [] });
    vi.mocked(getAccountName).mockResolvedValue("An");
    await renderLayout();
    expect(screen.getByLabelText(/Tên shop/)).toHaveValue("Shop An");
  });

  it("leaves the shop name empty for an account without a name", async () => {
    vi.mocked(getPrincipal).mockReturnValue({ ...seller, scopes: [] });
    await renderLayout();
    expect(screen.getByLabelText(/Tên shop/)).toHaveValue("");
  });

  it("reads no account for a seller", async () => {
    await renderLayout();
    expect(getAccountName).not.toHaveBeenCalled();
  });
});

describe("SellerLayout", () => {
  it("[Param-less layout uses the x-pathname header] uses x-pathname header", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    headerValues.pathname = "/seller/orders";
    await expect(SellerLayout({ children: null })).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fseller%2Forders",
    );
  });

  it("[Param-less layout uses the x-pathname header] keeps the query carried by x-pathname", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    headerValues.pathname = "/seller/orders?status=paid";
    await expect(SellerLayout({ children: null })).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fseller%2Forders%3Fstatus%3Dpaid",
    );
  });

  it("[Param-less layout uses the x-pathname header] absent header redirects to plain /login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(SellerLayout({ children: null })).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirect).toHaveBeenCalledWith("/login");
  });

  it("[Over-length path falls back to plain login] over-length x-pathname redirects to plain /login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    headerValues.pathname = `/seller/${"a".repeat(2100)}`;
    await expect(SellerLayout({ children: null })).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirect).toHaveBeenCalledWith("/login");
  });

  it("[Users UI: Seller layout shows the seller-account notice to a buyer] shows onboarding in place for a buyer", async () => {
    vi.mocked(getPrincipal).mockReturnValue({ ...seller, scopes: [] });
    headerValues.pathname = "/seller/new";
    await renderLayout();
    expect(redirect).not.toHaveBeenCalled();
    expect(screen.queryByText("page body")).toBeNull();
    expect(
      screen.getByRole("button", { name: "Đồng ý và trở thành Người Bán" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(new RegExp(SELLER_TERMS_VERSION)),
    ).toBeInTheDocument();
    expect(screen.queryByText("Cần tài khoản Người Bán")).toBeNull();
    expect(screen.queryByText(/Tài khoản bị hạn chế\?/)).toBeNull();
    expect(screen.queryByRole("link", { name: "Đăng ký bán hàng" })).toBeNull();
    expect(
      screen.getByRole("link", { name: "Về trang mua sắm" }),
    ).toHaveAttribute("href", "http://localhost:3000/");
    expect(
      screen.getByRole("button", { name: "Đăng xuất" }),
    ).toBeInTheDocument();
  });

  it("[Seller onboarding UI: an existing seller never sees onboarding] seller with listing.write sees no onboarding", async () => {
    await renderLayout();
    expect(screen.getByText("page body")).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "Đồng ý và trở thành Người Bán" }),
    ).toBeNull();
  });

  it("[Users UI: Seller layout shows the restricted notice] shows the restricted notice in place for a restricted seller", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      ...seller,
      scopes: ["listing.read"],
      status: "restricted",
    });
    await renderLayout();
    expect(redirect).not.toHaveBeenCalled();
    expect(screen.queryByText("page body")).toBeNull();
    expect(
      screen.getByText("Tài khoản Người Bán đang bị hạn chế"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Tài khoản bị hạn chế? Người bán bị hạn chế không thể dùng kênh người bán cho đến khi tài khoản được khôi phục.",
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText("Cần tài khoản Người Bán")).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Đồng ý và trở thành Người Bán" }),
    ).toBeNull();
    expect(screen.queryByRole("link", { name: "Đăng ký bán hàng" })).toBeNull();
    expect(
      screen.getByRole("button", { name: "Đăng xuất" }),
    ).toBeInTheDocument();
  });

  it("[Order lifecycle: a session without seller scope sees no seller orders] no seller orders without listing scope", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      ...seller,
      scopes: ["order.read"],
    });
    await renderLayout();
    expect(listSellerOrders).not.toHaveBeenCalled();
    expect(batchGetShops).not.toHaveBeenCalled();
  });

  it("shows the real shop name on the shop card", async () => {
    vi.mocked(batchGetShops).mockResolvedValue(
      new Map([[seller.id, { shopId: "sh1", name: "Cửa hàng Hoa Mai" }]]),
    );
    await renderLayout();
    expect(screen.getByText("page body")).toBeInTheDocument();
    expect(screen.getAllByText("Cửa hàng Hoa Mai").length).toBeGreaterThan(0);
    expect(screen.queryByText(/Shop #/)).toBeNull();
  });

  it("falls back to Shop # + 6 chars of the seller id for an empty name", async () => {
    await renderLayout();
    expect(screen.getAllByText("Shop #zxcvbn").length).toBeGreaterThan(0);
  });

  it("draws the menu folded from the cookie", async () => {
    cookieValues.set("work_nav_folded", "1");
    await renderLayout();
    expect(screen.getByRole("complementary")).toHaveClass("w-20");
  });

  it("folds the menu below lg when no choice is stored", async () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true }));
    await renderLayout();
    expect(screen.getByRole("complementary")).toHaveClass("w-20");
    vi.unstubAllGlobals();
  });

  it("replaces the sidebar with a menu button and its drawer below the md breakpoint", async () => {
    await renderLayout();
    expect(screen.getByRole("complementary")).toHaveClass("hidden", "md:flex");
    const menu = screen.getByRole("button", { name: "Mở menu" });
    const bar = menu.closest(".md\\:hidden");
    expect(bar).not.toBeNull();
    expect(bar).not.toHaveClass("hidden");

    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(menu);
    expect(
      within(screen.getByRole("dialog")).getByRole("link", {
        name: "Quản lý đơn hàng",
      }),
    ).toHaveAttribute("href", "/seller/orders");
  });
});
