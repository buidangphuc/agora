import type { ViewCheckoutGroup, ViewVoucherQuote } from "@/lib/gateway/orders";
import { CheckoutVoucherScope } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { PaymentStep } from "./CheckoutSteps";
import type { CheckoutState } from "./domain/checkoutParams";

vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
    showToast: vi.fn(),
  }),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: vi.fn(), push: vi.fn() }),
  usePathname: () => "/checkout",
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));

const NO_XU = {
  available: true,
  balance: 0,
  usable: 0,
  amount: 0,
  firstPurchaseNeeded: false,
};

const state: CheckoutState = {
  step: "payment",
  addr: "a1",
  pay: 0,
  items: [],
  sv: { s2: "SHOPA10" },
  xu: false,
  pv: "PLAT5",
};

function group(sellerId: string): ViewCheckoutGroup {
  return {
    sellerId,
    itemIds: [`ci-${sellerId}`],
    itemsSubtotal: 300000,
    shippingFee: 35000,
    isFreeShipping: false,
    shopVoucherCode: "",
    shopDiscountAmount: 0,
    platformDiscountAmount: 0,
    xuAmount: 0,
    totalAmount: 335000,
    estimatedDeliveryAt: null,
  };
}

const quotes: ViewVoucherQuote[] = [
  {
    code: "SHOPA10",
    scope: CheckoutVoucherScope.SHOP,
    sellerId: "s2",
    valid: false,
    refusal: VoucherRefusal.WRONG_SELLER,
    discountAmount: 0,
  },
  {
    code: "PLAT5",
    scope: CheckoutVoucherScope.PLATFORM,
    sellerId: "",
    valid: false,
    refusal: VoucherRefusal.EXPIRED,
    discountAmount: 0,
  },
];

beforeEach(() => vi.clearAllMocks());

describe("PaymentStep payment methods", () => {
  const radios = () =>
    screen.getAllByRole("radio").map((r) => r.getAttribute("value"));

  it("offers COD only and says so when the methods cannot be read", () => {
    render(
      <PaymentStep
        xu={NO_XU}
        total={100000}
        state={state}
        groups={[]}
        quotes={[]}
        enabledMethods={null}
      />,
    );
    expect(radios()).toEqual([String(PaymentMethod.COD)]);
    expect(
      screen.getByText(/Thanh toán trực tuyến hiện không khả dụng/),
    ).toBeInTheDocument();
  });

  it("keeps COD and leaves out a method the app does not know", () => {
    render(
      <PaymentStep
        xu={NO_XU}
        total={100000}
        state={state}
        groups={[]}
        quotes={[]}
        enabledMethods={[PaymentMethod.MOCK_CARD, 99 as PaymentMethod]}
      />,
    );
    expect(radios()).toEqual([
      String(PaymentMethod.COD),
      String(PaymentMethod.MOCK_CARD),
    ]);
    expect(screen.queryByText(/Thanh toán trực tuyến/)).toBeNull();
  });
});

describe("PaymentStep scoped voucher entry", () => {
  it("Checkout coherence: shop and platform vouchers go to their own slots: the payment step has one field per group and one platform field", () => {
    render(
      <PaymentStep
        xu={NO_XU}
        total={100000}
        state={state}
        groups={[group("s1"), group("s2")]}
        quotes={quotes}
        enabledMethods={[PaymentMethod.COD]}
      />,
    );
    expect(screen.getByTestId("shop-voucher-s1")).toBeInTheDocument();
    expect(screen.getByTestId("shop-voucher-s2")).toBeInTheDocument();
    expect(screen.getByTestId("platform-voucher")).toBeInTheDocument();
  });

  it("Checkout coherence: an invalid voucher shows its reason and no discount: each reason sits next to its own field", () => {
    render(
      <PaymentStep
        xu={NO_XU}
        total={100000}
        state={state}
        groups={[group("s1"), group("s2")]}
        quotes={quotes}
        enabledMethods={[PaymentMethod.COD]}
      />,
    );
    expect(
      within(screen.getByTestId("shop-voucher-s2")).getByText(
        "Mã giảm giá không áp dụng cho shop này.",
      ),
    ).toBeInTheDocument();
    expect(
      within(screen.getByTestId("platform-voucher")).getByText(
        "Mã giảm giá đã hết hạn.",
      ),
    ).toBeInTheDocument();
    expect(
      within(screen.getByTestId("shop-voucher-s1")).queryByText(
        "Mã giảm giá không áp dụng cho shop này.",
      ),
    ).toBeNull();
  });
});

describe("one main action per step on a phone", () => {
  it("hides the in-page continue below lg, where the bottom bar holds it", () => {
    render(
      <PaymentStep
        xu={NO_XU}
        total={100000}
        state={state}
        groups={[]}
        quotes={[]}
        enabledMethods={[]}
      />,
    );
    const next = screen.getByRole("link", { name: "Tiếp tục" });
    expect(next.parentElement).toHaveClass("hidden", "lg:block");
    expect(screen.getByRole("link", { name: "Quay lại" })).toBeVisible();
  });
});
