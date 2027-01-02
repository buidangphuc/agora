import { proto3 } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { isCheckoutEnabled } from "@/lib/flags";
import type { ViewAddress } from "@/lib/gateway/addresses";
import { listAddresses } from "@/lib/gateway/addresses";
import type { ViewCartItem } from "@/lib/gateway/cart";
import { getCart } from "@/lib/gateway/cart";
import type {
  ViewCheckoutGroup,
  ViewCheckoutPreview,
} from "@/lib/gateway/orders";
import { calculateShippingFee, previewCheckout } from "@/lib/gateway/orders";
import { listPaymentMethods } from "@/lib/gateway/payment";
import {
  listMyVouchers,
  listVouchers,
  previewVoucher,
} from "@/lib/gateway/promotion";
import { getPrincipal } from "@/lib/gateway/session";
import { CheckoutVoucherScope } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import { ErrorInfo as LimitInfo } from "@fe-platform/contract/errors";

import CheckoutLoading from "./loading";
import CheckoutPage from "./page";

const ErrorInfo = proto3.makeMessageType("google.rpc.ErrorInfo", [
  { no: 1, name: "reason", kind: "scalar", T: 9 },
  { no: 2, name: "domain", kind: "scalar", T: 9 },
]);

class RedirectSignal extends Error {}
const nav = vi.hoisted(() => ({
  redirect: vi.fn((url: string) => {
    throw new RedirectSignal(url);
  }),
}));

vi.mock("next/navigation", () => ({
  redirect: nav.redirect,
  notFound: vi.fn(),
  useRouter: () => ({ replace: vi.fn(), push: vi.fn() }),
  usePathname: () => "/checkout",
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@/lib/flags", () => ({ isCheckoutEnabled: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/lib/gateway/addresses", () => ({ listAddresses: vi.fn() }));
vi.mock("@/lib/gateway/cart", () => ({ getCart: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  calculateShippingFee: vi.fn(),
  previewCheckout: vi.fn(),
}));
vi.mock("@/lib/gateway/payment", () => ({ listPaymentMethods: vi.fn() }));
vi.mock("@/lib/gateway/promotion", () => ({
  listMyVouchers: vi.fn(),
  listVouchers: vi.fn(),
  previewVoucher: vi.fn(),
}));
vi.mock("@/features/order/actions", () => ({ checkoutAction: vi.fn() }));
vi.mock("@/features/voucher/actions", () => ({
  previewVoucherAction: vi.fn(),
}));
vi.mock("@/features/address/AddressModal", () => ({
  AddressModal: () => null,
}));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));

function addr(
  id: string,
  provinceName: string,
  isDefault = false,
): ViewAddress {
  return {
    id,
    userId: "u1",
    recipientName: `Người ${id}`,
    phone: "0900000000",
    street: "1 Đường A",
    province: provinceName === "Hà Nội" ? 1 : 48,
    provinceName,
    wardCode: provinceName === "Hà Nội" ? "00004" : "20242",
    wardName: "Phường A",
    isDefault,
  };
}

function item(
  price: number,
  qty = 1,
  extra: Partial<ViewCartItem> = {},
): ViewCartItem {
  return {
    id: "ci1",
    listingId: "l1",
    variantId: "",
    quantity: qty,
    unitPrice: price,
    title: "Áo thun",
    variantName: "",
    imageUrl: "",
    sellerId: "s1",
    sellerDisplayName: "",
    bundleId: "",
    bundleDiscount: 0,
    ...extra,
  };
}

function group(
  sellerId: string,
  extra: Partial<ViewCheckoutGroup> = {},
): ViewCheckoutGroup {
  return {
    sellerId,
    itemIds: ["ci1"],
    itemsSubtotal: 200000,
    shippingFee: 20000,
    isFreeShipping: false,
    shopVoucherCode: "",
    shopDiscountAmount: 0,
    platformDiscountAmount: 0,
    xuAmount: 0,
    totalAmount: 220000,
    estimatedDeliveryAt: null,
    ...extra,
  };
}

function preview(
  extra: Partial<ViewCheckoutPreview> = {},
): ViewCheckoutPreview {
  return {
    groups: [group("s1")],
    vouchers: [],
    itemsSubtotal: 200000,
    shippingFee: 20000,
    discountAmount: 0,
    totalAmount: 220000,
    shippingQuoted: true,
    shippingAddress: null,
    xu: {
      available: true,
      balance: 0,
      usable: 0,
      amount: 0,
      firstPurchaseNeeded: false,
    },
    ...extra,
  };
}

function setPreview(p: ViewCheckoutPreview) {
  vi.mocked(previewCheckout).mockResolvedValue(p);
}

function setCart(items: ViewCartItem[]) {
  vi.mocked(getCart).mockResolvedValue({
    userId: "u1",
    items,
    subtotal: items.reduce((a, i) => a + i.unitPrice * i.quantity, 0),
    totalItems: items.length,
    bundleDiscountTotal: 0,
  });
}

async function go(
  searchParams: Record<string, string | string[] | undefined> = {},
) {
  render(await CheckoutPage({ searchParams: Promise.resolve(searchParams) }));
}

async function redirectOf(
  searchParams: Record<string, string | string[] | undefined> = {},
) {
  try {
    await CheckoutPage({ searchParams: Promise.resolve(searchParams) });
  } catch (e) {
    if (e instanceof RedirectSignal) return e.message;
    throw e;
  }
  return null;
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "u1",
    name: "U",
    scopes: [],
  } as never);
  vi.mocked(isCheckoutEnabled).mockResolvedValue(true);
  vi.mocked(listAddresses).mockResolvedValue([
    addr("a1", "Đà Nẵng"),
    addr("a2", "Hồ Chí Minh", true),
  ]);
  setPreview(preview());
  vi.mocked(listPaymentMethods).mockResolvedValue([
    PaymentMethod.COD,
    PaymentMethod.MOCK_MOMO,
    PaymentMethod.MOCK_BANK,
    PaymentMethod.MOCK_CARD,
  ]);
  vi.mocked(listVouchers).mockResolvedValue([]);
  vi.mocked(listMyVouchers).mockResolvedValue({ ok: true, vouchers: [] });
  vi.mocked(previewVoucher).mockResolvedValue({
    valid: false,
    refusal: VoucherRefusal.UNSPECIFIED,
    discountAmount: 0,
    voucherId: "",
  });
  setCart([item(100000, 2)]);
});

describe("/checkout page redirects and gates", () => {
  it("Checkout coherence: an anonymous visitor cannot reach checkout or pay pages: guest is redirected to login without any call", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    const url = await redirectOf({ step: "confirm", addr: "a2" });
    expect(url).toMatch(/^\/login/);
    expect(previewCheckout).not.toHaveBeenCalled();
    expect(getCart).not.toHaveBeenCalled();
    expect(listAddresses).not.toHaveBeenCalled();
    const { checkoutAction } = await import("@/features/order/actions");
    expect(checkoutAction).not.toHaveBeenCalled();
  });

  it("Checkout coherence: an empty preview selection returns to the cart: cart is empty redirects to the cart", async () => {
    vi.mocked(previewCheckout).mockRejectedValue(
      new ConnectError(
        "reworded server text",
        Code.FailedPrecondition,
        undefined,
        [new ErrorInfo({ reason: "CART_EMPTY", domain: "order" })],
      ),
    );
    expect(await redirectOf({ step: "shipping", addr: "a2" })).toBe("/cart");
  });

  it("Checkout coherence: an empty preview selection returns to the cart: other failed preconditions are not turned into a redirect", async () => {
    vi.mocked(previewCheckout).mockRejectedValue(
      new ConnectError("address not found", Code.FailedPrecondition),
    );
    await expect(
      CheckoutPage({
        searchParams: Promise.resolve({ step: "shipping", addr: "a2" }),
      }),
    ).rejects.toThrow();
    expect(nav.redirect).not.toHaveBeenCalledWith("/cart");
  });

  it("a preview over the flash sale limit asks for a lower quantity", async () => {
    vi.mocked(previewCheckout).mockRejectedValue(
      new ConnectError("limit", Code.FailedPrecondition, undefined, [
        new LimitInfo({
          reason: "FLASH_BUYER_LIMIT",
          domain: "order",
          metadata: { allowed: "2" },
        }),
      ]),
    );
    render(
      await CheckoutPage({
        searchParams: Promise.resolve({ step: "shipping", addr: "a2" }),
      }),
    );
    expect(
      screen.getByText(
        "Bạn chỉ còn mua được 2 sản phẩm với giá flash sale. Vui lòng giảm số lượng trong giỏ hàng.",
      ),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Quay lại giỏ hàng" }),
    ).toHaveAttribute("href", "/cart");
    expect(screen.queryByTestId("order-total")).toBeNull();
  });

  it("redirects a skip-ahead with no address to step=address", async () => {
    const url = await redirectOf({ step: "confirm" });
    expect(url).toMatch(/^\/checkout\?step=address&addr=a2/);
  });

  it("redirects a stale ?addr= to step=address with the default address", async () => {
    const url = await redirectOf({ step: "payment", addr: "deleted" });
    expect(url).toContain("step=address");
    expect(url).toContain("addr=a2");
  });

  it("renders a Result (info) instead of the wizard when the kill-switch is off", async () => {
    vi.mocked(isCheckoutEnabled).mockResolvedValue(false);
    await go();
    expect(
      screen.getByText("Thanh toán tạm thời không khả dụng"),
    ).toBeInTheDocument();
    expect(screen.queryByTestId("order-summary")).toBeNull();
    expect(previewCheckout).not.toHaveBeenCalled();
  });
});

describe("/checkout heading", () => {
  it("names the page with one level-1 heading", async () => {
    await go();
    expect(
      screen.getAllByRole("heading", { level: 1 }).map((h) => h.textContent),
    ).toEqual(["Thanh toán đơn hàng"]);
  });

  it("names the page when checkout is switched off", async () => {
    vi.mocked(isCheckoutEnabled).mockResolvedValue(false);
    await go();
    expect(
      screen.getByRole("heading", { level: 1, name: "Thanh toán đơn hàng" }),
    ).toBeInTheDocument();
  });
});

describe("/checkout loading", () => {
  it("draws the heading of the page it stands for", () => {
    render(<CheckoutLoading />);
    expect(
      screen.getByRole("heading", { level: 1, name: "Thanh toán đơn hàng" }),
    ).toBeInTheDocument();
  });
});

describe("/checkout kill-switch", () => {
  it("the kill-switch Result links back to the cart and shows no stepper", async () => {
    vi.mocked(isCheckoutEnabled).mockResolvedValue(false);
    await go();
    expect(
      screen.getByRole("link", { name: "Quay lại giỏ hàng" }),
    ).toHaveAttribute("href", "/cart");
    expect(screen.queryByRole("navigation", { name: "Progress" })).toBeNull();
  });
});

describe("/checkout guest with a cart selection", () => {
  it("returns to the same selection after login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    expect(await redirectOf({ items: "ci1" })).toBe(
      "/login?returnUrl=%2Fcheckout%3Fitems%3Dci1",
    );
    expect(getCart).not.toHaveBeenCalled();
  });
});

describe("/checkout with xu", () => {
  const rich = {
    available: true,
    balance: 500000,
    usable: 220000,
    amount: 0,
    firstPurchaseNeeded: false,
  };

  it("asks the preview for xu only when the buyer chose them", async () => {
    setPreview(preview({ xu: rich }));
    await go({ step: "payment", addr: "a1" });
    expect(previewCheckout).toHaveBeenLastCalledWith(
      expect.objectContaining({ useXu: false }),
    );
    expect(screen.getByRole("checkbox", { name: /Dùng xu/ })).not.toBeChecked();
    await go({ step: "payment", addr: "a1", xu: "1" });
    expect(previewCheckout).toHaveBeenLastCalledWith(
      expect.objectContaining({ useXu: true }),
    );
  });

  it("hides the payment methods of a checkout of 0 dong", async () => {
    const NOTHING = "Đơn này không cần thanh toán";
    setPreview(
      preview({
        groups: [group("s1", { xuAmount: 220000, totalAmount: 0 })],
        totalAmount: 0,
        xu: { ...rich, amount: 220000 },
      }),
    );
    await go({ step: "payment", addr: "a1", xu: "1" });
    expect(screen.getByText(NOTHING)).toBeInTheDocument();
    expect(screen.queryAllByRole("radio")).toHaveLength(0);
    expect(screen.getByRole("checkbox", { name: /Dùng xu/ })).toBeChecked();
    expect(
      screen.getAllByRole("link", { name: "Tiếp tục" })[0],
    ).toHaveAttribute("href", expect.stringContaining("xu=1"));
    await go({ step: "confirm", addr: "a1", xu: "1" });
    expect(screen.getAllByText(NOTHING)).toHaveLength(2);
  });
});

describe("/checkout order summary shipping row", () => {
  it("shows Freeship in the group and the summary when every group ships free", async () => {
    setPreview(
      preview({
        groups: [group("s1", { shippingFee: 0, isFreeShipping: true })],
        itemsSubtotal: 500000,
        shippingFee: 0,
        totalAmount: 500000,
      }),
    );
    await go({ step: "shipping", addr: "a1" });
    expect(
      within(screen.getByTestId("checkout-group-s1")).getByText("Freeship"),
    ).toBeInTheDocument();
    expect(
      within(screen.getByTestId("order-summary")).getByText("Freeship"),
    ).toBeInTheDocument();
  });
});

describe("/checkout groups and totals from the preview", () => {
  const twoShops = () => {
    vi.mocked(getCart).mockResolvedValue({
      userId: "u1",
      items: [
        item(300000, 1, {
          id: "ci1",
          sellerId: "s1",
          sellerDisplayName: "Shop A",
          title: "Áo A",
        }),
        item(300000, 1, {
          id: "ci2",
          sellerId: "s2",
          sellerDisplayName: "Shop B",
          title: "Áo B",
        }),
      ],
      subtotal: 600000,
      totalItems: 2,
      bundleDiscountTotal: 0,
    });
  };

  it("Checkout coherence: two shops show two groups with their own shipping: two shops show two groups with their own shipping", async () => {
    twoShops();
    setPreview(
      preview({
        groups: [
          group("s1", {
            itemIds: ["ci1"],
            itemsSubtotal: 300000,
            shippingFee: 35000,
            totalAmount: 335000,
          }),
          group("s2", {
            itemIds: ["ci2"],
            itemsSubtotal: 300000,
            shippingFee: 35000,
            totalAmount: 335000,
          }),
        ],
        itemsSubtotal: 600000,
        shippingFee: 70000,
        totalAmount: 670000,
      }),
    );
    await go({ step: "shipping", addr: "a1" });
    const a = screen.getByTestId("checkout-group-s1");
    const b = screen.getByTestId("checkout-group-s2");
    for (const g of [a, b]) {
      expect(g).toHaveTextContent("300.000");
      expect(g).toHaveTextContent("35.000");
      expect(within(g).queryByText("Freeship")).toBeNull();
    }
    expect(screen.getAllByTestId(/^checkout-group-/)).toHaveLength(2);
    const summary = screen.getByTestId("order-summary");
    expect(within(summary).getByText("70.000đ")).toBeInTheDocument();
    expect(within(summary).getByTestId("order-total")).toHaveTextContent(
      "670.000",
    );
  });

  it("Checkout coherence: free shipping is decided per group: free shipping is decided per group", async () => {
    twoShops();
    setPreview(
      preview({
        groups: [
          group("s1", {
            itemIds: ["ci1"],
            itemsSubtotal: 500000,
            shippingFee: 0,
            isFreeShipping: true,
            totalAmount: 500000,
          }),
          group("s2", {
            itemIds: ["ci2"],
            itemsSubtotal: 300000,
            shippingFee: 35000,
            totalAmount: 335000,
          }),
        ],
        itemsSubtotal: 800000,
        shippingFee: 35000,
        totalAmount: 835000,
      }),
    );
    await go({ step: "shipping", addr: "a1" });
    const a = screen.getByTestId("checkout-group-s1");
    const b = screen.getByTestId("checkout-group-s2");
    expect(within(a).getByText("Freeship")).toBeInTheDocument();
    expect(b).toHaveTextContent("35.000");
    expect(within(b).queryByText("Freeship")).toBeNull();
    const summary = screen.getByTestId("order-summary");
    expect(within(summary).getByText("35.000đ")).toBeInTheDocument();
    expect(within(summary).queryByText("Freeship")).toBeNull();
  });

  it.each(["address", "shipping", "payment", "confirm"])(
    "Checkout coherence: the frontend adds nothing up: summary shows the response totals unchanged at step %s",
    async (step) => {
      twoShops();
      setPreview(
        preview({
          groups: [
            group("s1", {
              itemIds: ["ci1"],
              itemsSubtotal: 300000,
              shippingFee: 35000,
              totalAmount: 335000,
            }),
            group("s2", {
              itemIds: ["ci2"],
              itemsSubtotal: 300000,
              shippingFee: 35000,
              totalAmount: 335000,
            }),
          ],
          itemsSubtotal: 612345,
          shippingFee: 41000,
          discountAmount: 7000,
          totalAmount: 999000,
        }),
      );
      await go({ step, addr: "a1" });
      const summary = screen.getByTestId("order-summary");
      expect(within(summary).getByTestId("order-total")).toHaveTextContent(
        "999.000",
      );
      expect(within(summary).getByText("612.345đ")).toBeInTheDocument();
      expect(within(summary).getByText("41.000đ")).toBeInTheDocument();
      expect(within(summary).getByTestId("voucher-discount")).toHaveTextContent(
        "-7.000đ",
      );
    },
  );

  it("Checkout coherence: a failed preview shows no total: a failed preview raises and shows no total", async () => {
    vi.mocked(previewCheckout).mockRejectedValue(
      new ConnectError("down", Code.Unavailable),
    );
    await expect(
      CheckoutPage({
        searchParams: Promise.resolve({ step: "shipping", addr: "a2" }),
      }),
    ).rejects.toThrow();
    expect(nav.redirect).not.toHaveBeenCalled();
    expect(screen.queryByTestId("order-total")).toBeNull();
  });

  it("Checkout coherence: each checkout group shows its own date: each group shows its own delivery date", async () => {
    twoShops();
    setPreview(
      preview({
        groups: [
          group("s1", {
            itemIds: ["ci1"],
            estimatedDeliveryAt: "2026-10-18T10:00:00+07:00",
          }),
          group("s2", {
            itemIds: ["ci2"],
            estimatedDeliveryAt: "2026-10-20T10:00:00+07:00",
          }),
        ],
        shippingQuoted: true,
      }),
    );
    await go({ step: "shipping", addr: "a1" });
    expect(screen.getByTestId("checkout-group-s1")).toHaveTextContent(
      "Nhận hàng dự kiến 18/10",
    );
    expect(screen.getByTestId("checkout-group-s2")).toHaveTextContent(
      "Nhận hàng dự kiến 20/10",
    );
  });

  it("Checkout coherence: each checkout group shows its own date: no date when shipping is not quoted", async () => {
    twoShops();
    setPreview(
      preview({
        groups: [
          group("s1", {
            itemIds: ["ci1"],
            estimatedDeliveryAt: "2026-10-18T10:00:00+07:00",
          }),
          group("s2", {
            itemIds: ["ci2"],
            estimatedDeliveryAt: "2026-10-20T10:00:00+07:00",
          }),
        ],
        shippingQuoted: false,
      }),
    );
    await go({ step: "shipping", addr: "a1" });
    expect(screen.queryByText(/Nhận hàng dự kiến/)).toBeNull();
  });

  it("Checkout coherence: the frontend adds nothing up: confirm step shows the preview address and the groups", async () => {
    twoShops();
    setPreview(
      preview({
        groups: [
          group("s1", { itemIds: ["ci1"] }),
          group("s2", { itemIds: ["ci2"] }),
        ],
        shippingAddress: {
          id: "a1",
          recipientName: "Người Preview",
          phone: "0911111111",
          street: "99 Phố Preview",
          province: 48,
          provinceName: "Đà Nẵng",
          wardCode: "20242",
          wardName: "Phường A",
        },
      }),
    );
    const { checkoutAction } = await import("@/features/order/actions");
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    await go({ step: "confirm", addr: "a1" });
    expect(screen.getByText(/Người Preview/)).toBeInTheDocument();
    expect(screen.getByText(/99 Phố Preview/)).toBeInTheDocument();
    expect(screen.queryByText(/1 Đường A/)).toBeNull();
    expect(screen.getAllByTestId(/^checkout-group-/)).toHaveLength(2);
    const { setupUser } = await import("@/test/user");
    await setupUser().click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
    expect(checkoutAction).toHaveBeenCalledWith(
      expect.objectContaining({
        confirmedAddress: expect.objectContaining({
          recipientName: "Người Preview",
          street: "99 Phố Preview",
        }),
      }),
    );
  });
});

describe("/checkout payment methods", () => {
  const radios = () =>
    screen.getAllByRole("radio").map((r) => r.getAttribute("value"));

  it("offers only the payment methods the payment service lists", async () => {
    vi.mocked(listPaymentMethods).mockResolvedValue([
      PaymentMethod.COD,
      PaymentMethod.MOCK_BANK,
    ]);
    await go({ step: "payment", addr: "a1" });
    expect(radios()).toEqual([
      String(PaymentMethod.COD),
      String(PaymentMethod.MOCK_BANK),
    ]);
  });

  it("confirms with cash on delivery when the chosen method is not offered", async () => {
    vi.mocked(listPaymentMethods).mockResolvedValue([PaymentMethod.COD]);
    const { checkoutAction } = await import("@/features/order/actions");
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    await go({
      step: "confirm",
      addr: "a1",
      pay: String(PaymentMethod.MOCK_MOMO),
    });
    expect(
      screen.getByText("Thanh toán khi nhận hàng (COD)"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/Phương thức thanh toán đã chọn hiện không khả dụng/),
    ).toBeInTheDocument();
    const { setupUser } = await import("@/test/user");
    await setupUser().click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
    expect(checkoutAction).toHaveBeenCalledWith(
      expect.objectContaining({ paymentMethod: PaymentMethod.COD }),
    );
  });

  it("says nothing on the confirm step for a method that is offered", async () => {
    await go({
      step: "confirm",
      addr: "a1",
      pay: String(PaymentMethod.MOCK_MOMO),
    });
    expect(screen.getByText(/Ví điện tử/)).toBeInTheDocument();
    expect(screen.queryByText(/hiện không khả dụng/)).toBeNull();
  });

  it("offers cash on delivery only when the methods cannot be read", async () => {
    vi.mocked(listPaymentMethods).mockResolvedValue(null);
    await go({ step: "payment", addr: "a1" });
    expect(radios()).toEqual([String(PaymentMethod.COD)]);
    expect(
      screen.getByText(/Thanh toán trực tuyến hiện không khả dụng/),
    ).toBeInTheDocument();
  });
});

describe("/checkout items selection", () => {
  const threeLines = () =>
    vi.mocked(getCart).mockResolvedValue({
      userId: "u1",
      items: [
        item(100000, 1, { id: "ci1", title: "Sản phẩm A" }),
        item(100000, 1, { id: "ci2", title: "Sản phẩm B" }),
        item(100000, 1, { id: "ci3", title: "Sản phẩm C", sellerId: "s2" }),
      ],
      subtotal: 300000,
      totalItems: 3,
      bundleDiscountTotal: 0,
    });

  it("Checkout coherence: only the selected lines are quoted and listed: only the selected lines are quoted and listed", async () => {
    threeLines();
    setPreview(preview({ groups: [group("s1", { itemIds: ["ci2"] })] }));
    await go({ step: "confirm", addr: "a2", items: "ci2" });
    expect(previewCheckout).toHaveBeenCalledWith(
      expect.objectContaining({ itemIds: ["ci2"] }),
    );
    expect(screen.queryAllByText("Sản phẩm B").length).toBeGreaterThanOrEqual(
      1,
    );
    expect(screen.queryAllByText("Sản phẩm A")).toHaveLength(0);
    expect(screen.queryAllByText("Sản phẩm C")).toHaveLength(0);
  });

  it("Checkout coherence: no items param quotes the whole cart: no items param quotes the whole cart", async () => {
    threeLines();
    setPreview(
      preview({
        groups: [
          group("s1", { itemIds: ["ci1", "ci2"] }),
          group("s2", { itemIds: ["ci3"] }),
        ],
      }),
    );
    await go({ step: "confirm", addr: "a2" });
    expect(previewCheckout).toHaveBeenCalledWith(
      expect.objectContaining({ itemIds: [] }),
    );
    for (const t of ["Sản phẩm A", "Sản phẩm B", "Sản phẩm C"])
      expect(screen.queryAllByText(t).length).toBeGreaterThanOrEqual(1);
  });

  it("Checkout coherence: only the selected lines are quoted and listed: the address is sent to the preview", async () => {
    await go({ step: "shipping", addr: "a1" });
    expect(previewCheckout).toHaveBeenCalledWith(
      expect.objectContaining({ addressId: "a1" }),
    );
  });
});

describe("/checkout cart selection", () => {
  const lines = () =>
    vi.mocked(getCart).mockResolvedValue({
      userId: "u1",
      items: [
        item(100000, 1, { id: "l1", title: "Sản phẩm A" }),
        item(100000, 1, { id: "l2", title: "Sản phẩm B" }),
        item(100000, 1, { id: "l3", title: "Sản phẩm C", sellerId: "s2" }),
      ],
      subtotal: 300000,
      totalItems: 3,
      bundleDiscountTotal: 0,
    });

  it("Cart selection: checkout uses only the selected ids: selected ids reach preview and beacon", async () => {
    const { trackEcommerce } = await import("@fe-platform/analytics");
    lines();
    setPreview(preview({ groups: [group("s1", { itemIds: ["l2"] })] }));
    await go({ step: "confirm", addr: "a2", items: "l2" });
    expect(previewCheckout).toHaveBeenCalledWith(
      expect.objectContaining({ itemIds: ["l2"] }),
    );
    expect(trackEcommerce).toHaveBeenCalledWith(
      "begin_checkout",
      expect.objectContaining({
        items: [expect.objectContaining({ itemName: "Sản phẩm B" })],
      }),
    );
    const beginItems = vi
      .mocked(trackEcommerce)
      .mock.calls.find((c) => c[0] === "begin_checkout")?.[1] as {
      items: unknown[];
    };
    expect(beginItems.items).toHaveLength(1);
    expect(screen.queryAllByText("Sản phẩm B").length).toBeGreaterThanOrEqual(
      1,
    );
    expect(screen.queryAllByText("Sản phẩm A")).toHaveLength(0);
    expect(screen.queryAllByText("Sản phẩm C")).toHaveLength(0);
  });

  it("Cart selection: placing the order sends the selected ids: confirm step submits only the selected lines", async () => {
    const { checkoutAction } = await import("@/features/order/actions");
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    lines();
    setPreview(
      preview({
        groups: [
          group("s1", { itemIds: ["l1"] }),
          group("s2", { itemIds: ["l3"] }),
        ],
      }),
    );
    await go({ step: "confirm", addr: "a2", items: "l1,l3,ghost" });
    const { setupUser } = await import("@/test/user");
    await setupUser().click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
    expect(checkoutAction).toHaveBeenCalledTimes(1);
    expect(checkoutAction).toHaveBeenCalledWith(
      expect.objectContaining({ itemIds: ["l1", "l3"] }),
    );
  });

  it.each(["ghost", "ghost1,ghost2"])(
    "Cart selection: a selection naming no cart line returns to the cart: dead selection redirects to cart (%s)",
    async (items) => {
      lines();
      expect(await redirectOf({ step: "confirm", addr: "a2", items })).toBe(
        "/cart",
      );
      expect(previewCheckout).not.toHaveBeenCalled();
      const { checkoutAction } = await import("@/features/order/actions");
      expect(checkoutAction).not.toHaveBeenCalled();
    },
  );

  it("Cart selection: ids not in the cart are ignored at checkout: ghost ids are ignored", async () => {
    lines();
    setPreview(preview({ groups: [group("s1", { itemIds: ["l1"] })] }));
    await go({ step: "confirm", addr: "a2", items: "l1,ghost" });
    expect(nav.redirect).not.toHaveBeenCalled();
    expect(previewCheckout).toHaveBeenCalledWith(
      expect.objectContaining({ itemIds: ["l1"] }),
    );
    expect(screen.queryAllByText("Sản phẩm A").length).toBeGreaterThanOrEqual(
      1,
    );
    expect(screen.queryAllByText("Sản phẩm B")).toHaveLength(0);
    expect(screen.queryAllByText("Sản phẩm C")).toHaveLength(0);
  });

  it("Cart selection: an empty items parameter is the whole cart, not a redirect: empty items param is the whole cart", async () => {
    lines();
    setPreview(
      preview({
        groups: [
          group("s1", { itemIds: ["l1", "l2"] }),
          group("s2", { itemIds: ["l3"] }),
        ],
      }),
    );
    await go({ step: "confirm", addr: "a2", items: "" });
    expect(nav.redirect).not.toHaveBeenCalled();
    expect(previewCheckout).toHaveBeenCalledWith(
      expect.objectContaining({ itemIds: [] }),
    );
    for (const t of ["Sản phẩm A", "Sản phẩm B", "Sản phẩm C"])
      expect(screen.queryAllByText(t).length).toBeGreaterThanOrEqual(1);
  });

  it("Cart selection: the back link keeps the selection: back link carries the selection", async () => {
    lines();
    await go({ step: "shipping", addr: "a2", items: "l1,l3" });
    expect(
      screen.getByRole("link", { name: "Quay lại giỏ hàng" }),
    ).toHaveAttribute("href", "/cart?items=l1%2Cl3");
  });

  it("Cart selection: the back link keeps the selection: no selection links to the plain cart", async () => {
    lines();
    await go({ step: "shipping", addr: "a2" });
    expect(
      screen.getByRole("link", { name: "Quay lại giỏ hàng" }),
    ).toHaveAttribute("href", "/cart");
  });
});

describe("/checkout steps", () => {
  it("address step: default address selected, Tiếp tục carries addr into step=shipping", async () => {
    await go();
    expect(screen.getByText("Người a2")).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: "Tiếp tục" })[0],
    ).toHaveAttribute(
      "href",
      `/checkout?step=shipping&addr=a2&pay=${PaymentMethod.COD}`,
    );
  });

  it("no addresses: Empty state and a disabled Tiếp tục", async () => {
    vi.mocked(listAddresses).mockResolvedValue([]);
    await go();
    expect(
      screen.getByText("Bạn chưa có địa chỉ nhận hàng."),
    ).toBeInTheDocument();
    for (const b of screen.getAllByRole("button", { name: "Tiếp tục" })) {
      expect(b).toBeDisabled();
    }
  });

  it("mounts exactly one begin_checkout beacon-driven event for the page", async () => {
    const { trackEcommerce } = await import("@fe-platform/analytics");
    await go({ step: "shipping", addr: "a2" });
    expect(trackEcommerce).toHaveBeenCalledTimes(1);
    expect(trackEcommerce).toHaveBeenCalledWith(
      "begin_checkout",
      expect.objectContaining({ currency: "VND", value: 200000 }),
    );
  });
});

describe("/checkout keeps no local shipping, voucher or total rule", () => {
  it.each(["address", "shipping", "payment", "confirm"])(
    "Checkout coherence: checkout calls only the preview for figures: figures come from the preview only at step %s",
    async (step) => {
      await go({ step, addr: "a2", voucher: "OLD", pv: "PLAT5" });
      expect(previewCheckout).toHaveBeenCalled();
      expect(calculateShippingFee).not.toHaveBeenCalled();
      expect(previewVoucher).not.toHaveBeenCalled();
    },
  );
});

describe("/checkout scoped vouchers", () => {
  beforeEach(() => {
    vi.mocked(getCart).mockResolvedValue({
      userId: "u1",
      items: [
        item(300000, 1, { id: "ci1", sellerId: "s1", title: "Áo A" }),
        item(300000, 1, { id: "ci2", sellerId: "s2", title: "Áo B" }),
      ],
      subtotal: 600000,
      totalItems: 2,
      bundleDiscountTotal: 0,
    });
  });

  it("Checkout coherence: shop and platform vouchers go to their own slots: vouchers are sent in their own slots", async () => {
    setPreview(
      preview({
        groups: [
          group("s1", {
            itemIds: ["ci1"],
            itemsSubtotal: 300000,
            shopVoucherCode: "SHOPA10",
            shopDiscountAmount: 30000,
            platformDiscountAmount: 2500,
            totalAmount: 307500,
          }),
          group("s2", {
            itemIds: ["ci2"],
            itemsSubtotal: 300000,
            platformDiscountAmount: 2500,
            totalAmount: 332500,
          }),
        ],
        vouchers: [
          {
            code: "SHOPA10",
            scope: CheckoutVoucherScope.SHOP,
            sellerId: "s1",
            valid: true,
            refusal: VoucherRefusal.UNSPECIFIED,
            discountAmount: 30000,
          },
          {
            code: "PLAT5",
            scope: CheckoutVoucherScope.PLATFORM,
            sellerId: "",
            valid: true,
            refusal: VoucherRefusal.UNSPECIFIED,
            discountAmount: 5000,
          },
        ],
        itemsSubtotal: 600000,
        shippingFee: 70000,
        discountAmount: 35000,
        totalAmount: 635000,
      }),
    );
    await go({ step: "payment", addr: "a1", sv: "s1:SHOPA10", pv: "PLAT5" });
    expect(previewCheckout).toHaveBeenCalledWith(
      expect.objectContaining({
        shopVouchers: [{ sellerId: "s1", code: "SHOPA10" }],
        platformVoucherCode: "PLAT5",
      }),
    );
    expect(screen.getByTestId("shop-voucher-s1")).toBeInTheDocument();
    expect(screen.getByTestId("shop-voucher-s2")).toBeInTheDocument();
    expect(screen.getByTestId("platform-voucher")).toBeInTheDocument();
    expect(screen.getByTestId("shop-discount-s1")).toHaveTextContent("30.000");
    expect(screen.getByTestId("platform-share-s1")).toHaveTextContent("2.500");
    expect(screen.getByTestId("shop-discount-s2").textContent?.trim()).toBe(
      "-",
    );
    expect(screen.getByTestId("platform-share-s2")).toHaveTextContent("2.500");
  });

  it("Checkout coherence: shop and platform vouchers go to their own slots: available vouchers are listed per group seller", async () => {
    await go({ step: "payment", addr: "a1" });
    expect(listVouchers).toHaveBeenCalledWith("s1");
    expect(listVouchers).toHaveBeenCalledWith("s2");
  });

  it("Checkout coherence: an invalid voucher shows its reason and no discount: invalid voucher shows its reason", async () => {
    setPreview(
      preview({
        groups: [
          group("s1", {
            itemIds: ["ci1"],
            itemsSubtotal: 300000,
            shippingFee: 35000,
            totalAmount: 335000,
          }),
          group("s2", {
            itemIds: ["ci2"],
            itemsSubtotal: 300000,
            shippingFee: 35000,
            totalAmount: 335000,
          }),
        ],
        vouchers: [
          {
            code: "SHOPA10",
            scope: CheckoutVoucherScope.SHOP,
            sellerId: "s2",
            valid: false,
            refusal: VoucherRefusal.WRONG_SELLER,
            discountAmount: 0,
          },
        ],
        itemsSubtotal: 600000,
        shippingFee: 70000,
        discountAmount: 0,
        totalAmount: 670000,
      }),
    );
    await go({ step: "payment", addr: "a1", sv: "s2:SHOPA10" });
    const b = screen.getByTestId("shop-voucher-s2");
    expect(
      within(b).getByText("Mã giảm giá không áp dụng cho shop này."),
    ).toBeInTheDocument();
    expect(
      within(screen.getByTestId("shop-voucher-s1")).queryByText(
        "Mã giảm giá không áp dụng cho shop này.",
      ),
    ).toBeNull();
    expect(screen.getByTestId("shop-discount-s2").textContent?.trim()).toBe(
      "-",
    );
    expect(
      within(screen.getByTestId("order-summary")).getByTestId("order-total"),
    ).toHaveTextContent("670.000");
  });
});

describe("/checkout payment step own vouchers", () => {
  const welcome = {
    id: "v9",
    code: "WELCOME50",
    scope: 2,
    sellerId: "",
    discountType: 2,
    discountValue: 50000,
    minSpend: 200000,
    maxDiscount: 0,
    quota: 1,
    used: 0,
    startsAt: "",
    endsAt: "30/11/2026",
    kind: 2,
    ownerUserId: "u1",
  };

  it("W6 lists the own voucher code in the platform slot of the payment step", async () => {
    vi.mocked(listMyVouchers).mockResolvedValue({
      ok: true,
      vouchers: [welcome],
    } as never);
    await go({ step: "payment", addr: "a2" });
    expect(
      within(screen.getByTestId("platform-voucher")).getByRole("button", {
        name: "WELCOME50",
      }),
    ).toBeInTheDocument();
    expect(listMyVouchers).toHaveBeenCalledTimes(1);
  });

  it("W7 a failed own read renders the picker with no error banner", async () => {
    vi.mocked(listMyVouchers).mockResolvedValue({ ok: false });
    await go({ step: "payment", addr: "a2" });
    expect(listMyVouchers).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("platform-voucher")).toBeInTheDocument();
    expect(
      within(screen.getByTestId("platform-voucher")).queryByRole("button", {
        name: "WELCOME50",
      }),
    ).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("W8 the quote's invalid state for the applied own voucher is shown", async () => {
    vi.mocked(listMyVouchers).mockResolvedValue({
      ok: true,
      vouchers: [welcome],
    } as never);
    setPreview(
      preview({
        vouchers: [
          {
            code: "WELCOME50",
            scope: CheckoutVoucherScope.PLATFORM,
            sellerId: "",
            valid: false,
            refusal: VoucherRefusal.BELOW_MIN_SPEND,
            discountAmount: 0,
          },
        ],
      }),
    );
    await go({ step: "payment", addr: "a2", pv: "WELCOME50" });
    expect(
      within(screen.getByTestId("platform-voucher")).getByText(
        "Đơn hàng chưa đạt giá trị tối thiểu của mã giảm giá.",
      ),
    ).toBeInTheDocument();
    expect(
      within(screen.getByTestId("platform-voucher")).getByRole("button", {
        name: "WELCOME50",
      }),
    ).toBeInTheDocument();
  });

  it("W22 an anonymous visitor is redirected to login and listMyVouchers is never called", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    const url = await redirectOf({ step: "payment", addr: "a2" });
    expect(url).toMatch(/^\/login/);
    expect(listMyVouchers).not.toHaveBeenCalled();
  });

  it("W6 does not read own vouchers outside the payment step", async () => {
    await go({ step: "shipping", addr: "a2" });
    expect(listMyVouchers).not.toHaveBeenCalled();
  });
});

describe("/checkout combo discount", () => {
  it("C12 shows Giảm giá combo with the server total and the server merchandise total", async () => {
    vi.mocked(getCart).mockResolvedValue({
      userId: "u1",
      items: [item(75000, 2, { bundleId: "b1", bundleDiscount: 30000 })],
      subtotal: 150000,
      totalItems: 1,
      bundleDiscountTotal: 30000,
    });
    setPreview(
      preview({
        itemsSubtotal: 120000,
        totalAmount: 140000,
        groups: [group("s1", { itemsSubtotal: 120000, totalAmount: 140000 })],
      }),
    );
    await go({ step: "shipping", addr: "a2" });
    expect(screen.getAllByText("Giảm giá combo").length).toBeGreaterThan(0);
    expect(screen.getAllByTestId("bundle-discount")[0]).toHaveTextContent(
      "30.000",
    );
    expect(
      within(screen.getByTestId("order-summary")).getByTestId(
        "bundle-discount",
      ),
    ).toHaveTextContent("30.000");
    expect(
      within(screen.getByTestId("order-summary")).getByText(/120\.000/),
    ).toBeInTheDocument();
  });

  it("C13 shows no Giảm giá combo row when the server dropped the bundle", async () => {
    vi.mocked(getCart).mockResolvedValue({
      userId: "u1",
      items: [item(75000, 2)],
      subtotal: 150000,
      totalItems: 1,
      bundleDiscountTotal: 0,
    });
    setPreview(preview({ itemsSubtotal: 150000, totalAmount: 170000 }));
    await go({ step: "shipping", addr: "a2" });
    expect(screen.queryByText("Giảm giá combo")).not.toBeInTheDocument();
    expect(
      within(screen.getByTestId("order-summary")).getByText(/150\.000/),
    ).toBeInTheDocument();
  });
});

describe("/checkout accessibility", () => {
  const twoShops = {
    groups: [group("s1"), group("s2", { itemIds: ["ci2"] })],
  };

  it.each([
    ["address", {}],
    ["shipping", twoShops],
    ["payment", twoShops],
    ["confirm", twoShops],
  ])("the %s step has no axe violations", async (step, extra) => {
    setCart([item(100000, 2), item(100000, 1, { id: "ci2", sellerId: "s2" })]);
    setPreview(preview(extra));
    await go({ step, addr: "a2", pay: String(PaymentMethod.COD) });
    expect(await violations(document.body)).toEqual([]);
  });

  it("the payment step with a refused voucher has no axe violations", async () => {
    setPreview(
      preview({
        shippingQuoted: false,
        vouchers: [
          {
            code: "BOGUS",
            scope: CheckoutVoucherScope.PLATFORM,
            sellerId: "",
            applied: false,
            discountAmount: 0,
            refusal: VoucherRefusal.CODE_NOT_FOUND,
          } as never,
        ],
      }),
    );
    await go({ step: "payment", addr: "a2", voucher: "BOGUS" });
    expect(await violations(document.body)).toEqual([]);
  });
});
