import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { isCheckoutEnabled } from "@/lib/flags";
import type { ViewCart, ViewCartItem } from "@/lib/gateway/cart";
import { getCartWithShopNames } from "@/lib/gateway/cart";
import {
  type ViewVoucher,
  listMyVouchers,
  listVouchers,
  previewVoucher,
} from "@/lib/gateway/promotion";
import { getPrincipal } from "@/lib/gateway/session";
import { redirect } from "next/navigation";

import CartPage from "./page";

vi.mock("@/lib/flags", () => ({ isCheckoutEnabled: vi.fn() }));
vi.mock("@/lib/gateway/cart", () => ({ getCartWithShopNames: vi.fn() }));
vi.mock("@/lib/gateway/promotion", () => ({
  listVouchers: vi.fn(),
  listMyVouchers: vi.fn(),
  previewVoucher: vi.fn(),
}));
vi.mock("@/features/cart/actions", () => ({
  updateCartItemAction: vi.fn(),
  removeFromCartAction: vi.fn(),
  clearCartAction: vi.fn(),
}));
vi.mock("@/features/voucher/actions", () => ({
  previewVoucherAction: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/features/recommendations/CartCrossSellRow", () => ({
  CartCrossSellRow: () => null,
}));
vi.mock("next/navigation", () => ({
  redirect: vi.fn((url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  }),
  useRouter: () => ({ replace: vi.fn() }),
  usePathname: () => "/cart",
  useSearchParams: () => new URLSearchParams(),
}));

function item(id: string, sellerId: string, name: string): ViewCartItem {
  return {
    id,
    listingId: `l-${id}`,
    variantId: "",
    quantity: 1,
    unitPrice: 100000,
    title: `Sản phẩm ${id}`,
    variantName: "",
    imageUrl: "",
    sellerId,
    sellerDisplayName: name,
    bundleId: "",
    bundleDiscount: 0,
  };
}

function cartOf(items: ViewCartItem[]): ViewCart {
  return {
    userId: "u1",
    items,
    subtotal: items.reduce((a, i) => a + i.unitPrice * i.quantity, 0),
    totalItems: items.length,
    bundleDiscountTotal: 0,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({ id: "u1" } as never);
  vi.mocked(isCheckoutEnabled).mockResolvedValue(true);
  vi.mocked(listVouchers).mockResolvedValue([]);
  vi.mocked(listMyVouchers).mockResolvedValue({ ok: true, vouchers: [] });
  vi.mocked(previewVoucher).mockResolvedValue({
    valid: false,
    refusal: VoucherRefusal.UNSPECIFIED,
    discountAmount: 0,
    voucherId: "",
  });
});

async function renderPage(searchParams = {}) {
  render(await CartPage({ searchParams: Promise.resolve(searchParams) }));
}

describe("/cart page guard", () => {
  it("[Cart page guard covers update and remove] cart page redirects with returnUrl", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(renderPage()).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/login?returnUrl=%2Fcart");
    expect(getCartWithShopNames).not.toHaveBeenCalled();
  });

  it("[Cart page guard covers update and remove] keeps the voucher query", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(renderPage({ voucher: "A1" })).rejects.toThrow(
      "NEXT_REDIRECT",
    );
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fcart%3Fvoucher%3DA1",
    );
  });

  it("[Cart page guard covers update and remove] a signed-in shopper is not redirected", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(cartOf([]));
    await renderPage();
    expect(redirect).not.toHaveBeenCalled();
  });
});

describe("/cart page", () => {
  it("renders the Empty state with a continue-shopping link and no summary or buy button", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(cartOf([]));
    await renderPage();
    expect(screen.getByText("Giỏ hàng của bạn đang trống")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Tiếp tục mua sắm" }),
    ).toHaveAttribute("href", "/");
    expect(screen.queryByTestId("order-summary")).not.toBeInTheDocument();
    expect(screen.queryByText("Mua hàng")).not.toBeInTheDocument();
  });

  it("groups two shops, shows real names and the summary subtotal", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Cửa hàng Hoa Mai"), item("b", "s2", "")]),
    );
    await renderPage();
    expect(screen.getAllByTestId("cart-shop-group")).toHaveLength(2);
    expect(screen.getByText("Cửa hàng Hoa Mai")).toBeInTheDocument();
    expect(screen.getByText("Shop #s2")).toBeInTheDocument();
    expect(screen.getByTestId("order-total")).toHaveTextContent("200.000");
    expect(
      screen.getByRole("button", { name: "Xóa tất cả" }),
    ).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: "Mua hàng" })[0],
    ).toHaveAttribute("href", "/checkout?items=a%2Cb");
  });

  it("keeps each shop's item in its own linked group and sums both in the subtotal", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([
        item("a", "s1", "Shop Alpha"),
        { ...item("b", "s2", "Shop Beta"), unitPrice: 200000 },
      ]),
    );
    await renderPage();
    const linksOf = (group: HTMLElement) =>
      within(group)
        .getAllByRole("link")
        .map((l) => [l.textContent, l.getAttribute("href")]);
    expect(screen.getAllByTestId("cart-shop-group").map(linksOf)).toEqual([
      [
        ["Shop Alpha", "/shop/s1"],
        ["Sản phẩm a", "/listing/l-a"],
      ],
      [
        ["Shop Beta", "/shop/s2"],
        ["Sản phẩm b", "/listing/l-b"],
      ],
    ]);
    expect(screen.queryByText(/Shop #/)).not.toBeInTheDocument();
    expect(
      within(screen.getByTestId("order-summary")).getByText(/Tạm tính/)
        .nextElementSibling,
    ).toHaveTextContent("300.000");
  });

  it("disables Mua hàng and explains with an Alert when the kill-switch is off", async () => {
    vi.mocked(isCheckoutEnabled).mockResolvedValue(false);
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop")]),
    );
    await renderPage();
    const buttons = screen.getAllByRole("button", { name: "Mua hàng" });
    for (const b of buttons) {
      expect(b).toBeDisabled();
      expect(b).toHaveAttribute("aria-disabled", "true");
    }
    for (const id of ["mobile-summary-bar", "order-summary"]) {
      expect(
        within(screen.getByTestId(id)).getByText(
          /Thanh toán tạm thời không khả dụng/,
        ),
      ).toBeInTheDocument();
    }
    expect(
      screen.queryByRole("link", { name: "Mua hàng" }),
    ).not.toBeInTheDocument();
  });

  it("applies a server-previewed voucher to the summary and keeps it out of the checkout link", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop")]),
    );
    vi.mocked(previewVoucher).mockResolvedValue({
      valid: true,
      refusal: VoucherRefusal.UNSPECIFIED,
      discountAmount: 10000,
      voucherId: "v1",
    });
    await renderPage({ voucher: "SAVE10" });
    expect(previewVoucher).toHaveBeenCalledWith("SAVE10", 100000, "s1");
    expect(screen.getByTestId("voucher-discount")).toHaveTextContent(
      "-10.000đ",
    );
    expect(screen.getByTestId("order-total")).toHaveTextContent("90.000");
    expect(
      screen.getAllByRole("link", { name: "Mua hàng" })[0],
    ).toHaveAttribute("href", "/checkout?items=a");
  });

  it("ignores an invalid ?voucher= (no discount, selection-only checkout link)", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop")]),
    );
    await renderPage({ voucher: "BOGUS" });
    expect(screen.getByTestId("voucher-discount")).toHaveTextContent("-");
    expect(
      screen.getAllByRole("link", { name: "Mua hàng" })[0],
    ).toHaveAttribute("href", "/checkout?items=a");
  });

  it("leaves the room for the mobile bar to the page body and has the bar", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop")]),
    );
    await renderPage();
    expect(screen.getByTestId("mobile-summary-bar")).toBeInTheDocument();
    expect(
      screen.getByRole("heading", { level: 1 }).closest("section"),
    ).not.toHaveClass("pb-24");
  });

  it("[Cart selection: the checkout kill switch keeps the buy action disabled] kill switch disables buy even with a selection", async () => {
    vi.mocked(isCheckoutEnabled).mockResolvedValue(false);
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop"), item("b", "s1", "Shop")]),
    );
    await renderPage({ items: "a,b" });
    expect(screen.getByTestId("cart-line-checkbox-a")).toBeChecked();
    expect(
      screen.queryByRole("link", { name: "Mua hàng" }),
    ).not.toBeInTheDocument();
    for (const b of screen.getAllByRole("button", { name: "Mua hàng" })) {
      expect(b).toBeDisabled();
    }
    for (const id of ["mobile-summary-bar", "order-summary"]) {
      expect(
        within(screen.getByTestId(id)).getByText(
          /Thanh toán tạm thời không khả dụng/,
        ),
      ).toBeInTheDocument();
    }
  });

  it("[Cart selection: an anonymous visitor cannot reach the selectable cart] anonymous is redirected to login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(renderPage({ items: "l1" })).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fcart%3Fitems%3Dl1",
    );
    expect(getCartWithShopNames).not.toHaveBeenCalled();
    expect(screen.queryAllByRole("checkbox")).toHaveLength(0);
  });

  it("[Cart selection: the back link from checkout restores the selection] page seeds the island from ?items= and ignores unknown ids", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([
        item("a", "s1", "Shop"),
        item("b", "s1", "Shop"),
        item("c", "s2", "Shop 2"),
      ]),
    );
    await renderPage({ items: "b,ghost" });
    expect(screen.getByTestId("cart-line-checkbox-a")).not.toBeChecked();
    expect(screen.getByTestId("cart-line-checkbox-b")).toBeChecked();
    expect(screen.getByTestId("cart-line-checkbox-c")).not.toBeChecked();
    expect(
      screen.getAllByRole("link", { name: "Mua hàng" })[0],
    ).toHaveAttribute("href", "/checkout?items=b");
  });

  it("[Cart selection: an items parameter with no current line ticks everything] page ticks every line when ?items= names no cart line", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop"), item("b", "s2", "Shop 2")]),
    );
    await renderPage({ items: "ghost" });
    expect(screen.getByTestId("cart-line-checkbox-a")).toBeChecked();
    expect(screen.getByTestId("cart-line-checkbox-b")).toBeChecked();
  });

  it("[Cart selection: every line is ticked by default] page renders a row and a checkbox per line server-side", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([
        item("a", "s1", "Shop"),
        item("b", "s1", "Shop"),
        item("c", "s2", "Shop 2"),
      ]),
    );
    await renderPage();
    expect(screen.getAllByTestId(/^cart-line-checkbox-/)).toHaveLength(3);
    expect(screen.getAllByTestId(/^cart-shop-checkbox-/)).toHaveLength(2);
  });
});

describe("/cart page combos", () => {
  const comboLine = (id: string, d: number) => ({
    ...item(id, "s1", "Shop"),
    bundleId: "b1",
    bundleDiscount: d,
  });

  it("C8 shows the Combo label and the Giảm giá combo row with the server total", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue({
      ...cartOf([comboLine("a", 10000), comboLine("b", 20000)]),
      bundleDiscountTotal: 30000,
    });
    await renderPage();
    expect(screen.getAllByText("Combo")).toHaveLength(1);
    expect(screen.getAllByText("Giảm giá combo").length).toBeGreaterThan(0);
    expect(screen.getAllByTestId("bundle-discount")[0]).toHaveTextContent(
      "30.000",
    );
    expect(
      within(screen.getByTestId("order-summary")).getByTestId(
        "bundle-discount",
      ),
    ).toHaveTextContent("30.000");
  });

  it("C9 shows no Combo label and no Giảm giá combo row without bundles", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop")]),
    );
    await renderPage();
    expect(screen.queryByText("Combo")).not.toBeInTheDocument();
    expect(screen.queryByText("Giảm giá combo")).not.toBeInTheDocument();
  });
});

describe("/cart accessibility", () => {
  it.each([
    ["with every line ticked", 0],
    ["with some lines ticked", 1],
  ])(
    "a cart of two shops %s has no axe violations",
    async (_name, unticked) => {
      vi.mocked(getCartWithShopNames).mockResolvedValue(
        cartOf([
          item("a", "s1", "Cửa hàng Hoa Mai"),
          item("b", "s1", "Cửa hàng Hoa Mai"),
          item("c", "s2", ""),
        ]),
      );
      await renderPage();
      const lines = screen.getAllByRole("checkbox", { name: /Sản phẩm/ });
      for (const line of lines.slice(0, unticked)) fireEvent.click(line);
      expect(
        screen
          .getAllByRole("checkbox", { name: /Sản phẩm/ })
          .filter(
            (line) =>
              !(line as HTMLInputElement).checked &&
              line.getAttribute("aria-checked") !== "true",
          ),
      ).toHaveLength(unticked);
      expect(await violations(document.body)).toEqual([]);
    },
  );

  it("an empty cart has no axe violations", async () => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(cartOf([]));
    await renderPage();
    expect(await violations(document.body)).toEqual([]);
  });

  it("a cart that cannot be bought has no axe violations", async () => {
    vi.mocked(isCheckoutEnabled).mockResolvedValue(false);
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop")]),
    );
    await renderPage();
    expect(await violations(document.body)).toEqual([]);
  });
});

describe("/cart page: vouchers of the buyer", () => {
  const offer = (code: string, scope: number, sellerId = "") =>
    ({ id: code, code, scope, sellerId }) as ViewVoucher;
  const codes = (group: string) =>
    within(screen.getByRole("group", { name: group }))
      .getAllByRole("radio")
      .map((r) => (r as HTMLInputElement).value);

  beforeEach(() => {
    vi.mocked(getCartWithShopNames).mockResolvedValue(
      cartOf([item("a", "s1", "Shop A")]),
    );
    vi.mocked(listVouchers).mockResolvedValue([offer("SHOPA", 1, "s1")]);
  });

  it("offers the buyer's vouchers that fit the shop of the cart", async () => {
    vi.mocked(listMyVouchers).mockResolvedValue({
      ok: true,
      vouchers: [
        offer("WELCOME", 2),
        offer("PLATFORM", 2),
        offer("SAVEDA", 1, "s1"),
        offer("SAVEDB", 1, "s2"),
      ],
    });
    await renderPage();
    fireEvent.click(screen.getByRole("button", { name: "Chọn hoặc nhập mã" }));
    expect(codes("Voucher của bạn")).toEqual(["WELCOME", "PLATFORM", "SAVEDA"]);
    expect(codes("Voucher khả dụng")).toEqual(["SHOPA"]);
  });

  it("keeps the shop vouchers when the buyer's list fails", async () => {
    vi.mocked(listMyVouchers).mockResolvedValue({ ok: false });
    await renderPage();
    fireEvent.click(screen.getByRole("button", { name: "Chọn hoặc nhập mã" }));
    expect(codes("Voucher khả dụng")).toEqual(["SHOPA"]);
    expect(screen.queryByRole("group", { name: "Voucher của bạn" })).toBeNull();
  });
});
