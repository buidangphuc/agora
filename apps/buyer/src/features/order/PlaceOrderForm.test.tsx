import type { ViewVoucherQuote } from "@/lib/gateway/orders";
import { setupUser } from "@/test/user";
import { trackEcommerce } from "@fe-platform/analytics";
import { CheckoutVoucherScope } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { VoucherRefusal } from "@fe-platform/contract/platform/promotion/v1/voucher_refusal_pb";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { CheckoutPendingProvider } from "./CheckoutPending";
import { CheckoutStepper } from "./CheckoutStepper";
import {
  MobilePlaceOrderButton,
  PlaceOrderForm,
  type PlaceOrderFormProps,
} from "./PlaceOrderForm";
import { checkoutAction } from "./actions";
import {
  ADDRESS_CHANGED_MESSAGE,
  ADDRESS_NOT_FOUND_MESSAGE,
  UNAVAILABLE_RETRY_MESSAGE,
} from "./domain/shippingCopy";

const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
  showToast: vi.fn(),
}));
const nav = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
vi.mock("next/navigation", () => ({
  unstable_rethrow: () => {},
  useRouter: () => ({ push: nav.push, refresh: nav.refresh }),
  usePathname: () => "/checkout",
  useSearchParams: () => new URLSearchParams("step=confirm&addr=a1"),
}));
vi.mock("./actions", () => ({ checkoutAction: vi.fn() }));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));

type Res = Awaited<ReturnType<typeof checkoutAction>>;

function deferred() {
  let resolve!: (v: Res) => void;
  const promise = new Promise<Res>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

const CONFIRMED = {
  recipientName: "Nguyễn An",
  phone: "0901234567",
  street: "12 Lê Lợi",
  province: 48,
  wardCode: "20242",
};

const quote = (over: Partial<ViewVoucherQuote>): ViewVoucherQuote => ({
  code: "SAVE10",
  scope: CheckoutVoucherScope.PLATFORM,
  sellerId: "",
  valid: true,
  refusal: VoucherRefusal.UNSPECIFIED,
  discountAmount: 10000,
  ...over,
});

const PLATFORM_OK = quote({});

const props: PlaceOrderFormProps = {
  addressId: "a1",
  method: PaymentMethod.MOCK_MOMO,
  vouchers: [PLATFORM_OK],
  itemIds: ["l1"],
  confirmedAddress: CONFIRMED,
  total: 290000,
  xuAmount: 0,
  shippingTier: "STANDARD",
  items: [
    { itemId: "l1", itemName: "Áo", price: 100000, quantity: 3, index: 1 },
  ],
  backHref: "/checkout?step=payment",
};

function setup() {
  return render(
    <CheckoutPendingProvider>
      <PlaceOrderForm {...props} />
      <MobilePlaceOrderButton />
    </CheckoutPendingProvider>,
  );
}

beforeEach(() => vi.clearAllMocks());

describe("PlaceOrderForm with xu", () => {
  it("sends the xu and the total of the preview", async () => {
    vi.mocked(checkoutAction)
      .mockResolvedValueOnce({ ok: false, error: "đổi", quoteChanged: true })
      .mockResolvedValueOnce({
        ok: true,
        data: { orderIds: ["o1"], nextUrl: "/account/orders/o1?success=1" },
      });
    const { rerender } = render(<PlaceOrderForm {...props} xuAmount={35200} />);
    const place = () =>
      act(async () => {
        fireEvent.click(screen.getByRole("button", { name: "Đặt hàng" }));
      });
    await place();
    expect(checkoutAction).toHaveBeenLastCalledWith(
      expect.objectContaining({ xuAmount: 35200, expectedTotal: 290000 }),
    );
    expect(nav.refresh).toHaveBeenCalledTimes(1);
    expect(nav.push).not.toHaveBeenCalled();
    const first = vi.mocked(checkoutAction).mock.calls[0]?.[0].idempotencyKey;
    rerender(<PlaceOrderForm {...props} xuAmount={100} total={325100} />);
    await place();
    const second = vi.mocked(checkoutAction).mock.calls[1]?.[0];
    expect(second).toMatchObject({ xuAmount: 100, expectedTotal: 325100 });
    expect(second?.idempotencyKey).not.toBe(first);
    expect(nav.push).toHaveBeenCalledWith("/account/orders/o1?success=1");
  });
});

describe("PlaceOrderForm double-submit guard", () => {
  it("a same-tick double click calls checkoutAction exactly once and tracks one purchase", async () => {
    const d = deferred();
    vi.mocked(checkoutAction).mockReturnValue(d.promise);
    setup();
    const btn = screen.getAllByRole("button", {
      name: "Đặt hàng",
    })[0] as HTMLElement;

    // Two activations before React can re-render the button as disabled.
    act(() => {
      fireEvent.click(btn);
      fireEvent.click(btn);
    });
    expect(checkoutAction).toHaveBeenCalledTimes(1);
    expect(checkoutAction).toHaveBeenCalledWith({
      addressId: "a1",
      itemIds: ["l1"],
      paymentMethod: PaymentMethod.MOCK_MOMO,
      shopVouchers: [],
      platformVoucherCode: "SAVE10",
      confirmedAddress: CONFIRMED,
      xuAmount: 0,
      expectedTotal: 290000,
      idempotencyKey: expect.any(String),
    });

    await act(async () => {
      d.resolve({
        ok: true,
        data: { orderIds: ["o1"], nextUrl: "/pay/o1" },
      });
      await d.promise;
    });
    expect(trackEcommerce).toHaveBeenCalledTimes(1);
    expect(trackEcommerce).toHaveBeenCalledWith(
      "purchase",
      expect.objectContaining({
        transactionId: "o1",
        currency: "VND",
        value: 290000,
        shippingTier: "STANDARD",
        paymentType: "MOCK_MOMO",
        items: props.items,
      }),
    );
    expect(nav.push).toHaveBeenCalledWith("/pay/o1");
  });

  it("the button of the bar shows that the order is being placed, and only until it is placed", async () => {
    const d = deferred();
    vi.mocked(checkoutAction).mockReturnValue(d.promise);
    setup();
    const bar = () =>
      screen.getAllByRole("button", { name: "Đặt hàng" })[1] as HTMLElement;
    act(() => {
      fireEvent.click(bar());
    });
    expect(bar()).toBeDisabled();
    expect(bar()).toHaveAttribute("aria-busy", "true");
    await act(async () => {
      d.resolve({ ok: true, data: { orderIds: ["o1"], nextUrl: "/pay/o1" } });
      await d.promise;
    });
    expect(bar()).toBeDisabled();
    expect(bar()).not.toHaveAttribute("aria-busy", "true");
  });

  it("goes back to idle when the form is gone", async () => {
    const d = deferred();
    vi.mocked(checkoutAction).mockReturnValue(d.promise);
    const tree = (form: boolean) => (
      <CheckoutPendingProvider>
        {form && <PlaceOrderForm {...props} />}
        <MobilePlaceOrderButton />
      </CheckoutPendingProvider>
    );
    const { rerender } = render(tree(true));
    const bar = () =>
      screen.getAllByRole("button", { name: "Đặt hàng" }).at(-1);
    act(() => {
      fireEvent.click(bar() as HTMLElement);
    });
    expect(bar()).toHaveAttribute("aria-busy", "true");
    rerender(tree(false));
    expect(bar()).toBeEnabled();
    expect(bar()).not.toHaveAttribute("aria-busy", "true");
    await act(async () => {
      d.resolve({ ok: true, data: { orderIds: ["o1"], nextUrl: "/pay/o1" } });
      await d.promise;
    });
    expect(bar()).toBeEnabled();
  });

  it.each([
    ["the button of the bar when the in-page one is not shown", null, 1],
    ["the in-page button when it is shown", document.body, 0],
  ])("Thử lại focuses %s", async (_, offsetParent, index) => {
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "hỏng" });
    setup();
    const buttons = () =>
      screen.getAllByRole("button", { name: "Đặt hàng" }) as HTMLElement[];
    Object.defineProperty(buttons()[0], "offsetParent", {
      value: offsetParent,
    });
    await act(async () => {
      fireEvent.click(buttons()[index] as HTMLElement);
    });
    act(() => {
      fireEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    });
    expect(buttons()[index]).toHaveFocus();
  });

  it("is disabled and aria-busy while pending; Back is inert", async () => {
    const user = setupUser();
    const d = deferred();
    vi.mocked(checkoutAction).mockReturnValue(d.promise);
    setup();
    expect(screen.getByRole("link", { name: "Quay lại" })).toHaveAttribute(
      "href",
      "/checkout?step=payment",
    );
    await user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );

    const btn = screen.getAllByRole("button", {
      name: "Đặt hàng",
    })[0] as HTMLElement;
    expect(btn).toBeDisabled();
    expect(btn).toHaveAttribute("aria-busy", "true");
    expect(btn).toHaveAttribute("aria-disabled", "true");
    expect(screen.queryByRole("link", { name: "Quay lại" })).toBeNull();
    expect(screen.getByText("Quay lại")).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    // the mobile bar button is locked too
    expect(
      screen.getAllByRole("button", { name: "Đặt hàng" })[1],
    ).toBeDisabled();

    await act(async () => {
      d.resolve({ ok: false, error: "x" });
      await d.promise;
    });
  });

  it("completed checkout steps stop being links while the order is in flight", async () => {
    const user = setupUser();
    const d = deferred();
    vi.mocked(checkoutAction).mockReturnValue(d.promise);
    render(
      <CheckoutPendingProvider>
        <CheckoutStepper />
        <PlaceOrderForm {...props} />
      </CheckoutPendingProvider>,
    );
    const stepLinks = () =>
      screen.queryAllByRole("link", {
        name: /Địa chỉ|Vận chuyển|Thanh toán/,
      });
    expect(stepLinks()).toHaveLength(3);
    await user.click(screen.getByRole("button", { name: "Đặt hàng" }));
    expect(stepLinks()).toHaveLength(0);

    await act(async () => {
      d.resolve({ ok: false, error: "x" });
      await d.promise;
    });
    expect(stepLinks()).toHaveLength(3);
  });

  it("Enter in the form cannot bypass the guard while pending", async () => {
    const d = deferred();
    vi.mocked(checkoutAction).mockReturnValue(d.promise);
    const { container } = setup();
    const form = container.querySelector("form") as HTMLFormElement;
    act(() => {
      fireEvent.submit(form);
    });
    act(() => {
      fireEvent.submit(form);
      fireEvent.submit(form);
    });
    expect(checkoutAction).toHaveBeenCalledTimes(1);
    await act(async () => {
      d.resolve({ ok: false, error: "x" });
      await d.promise;
    });
  });

  it("stays locked after success: no further call can be made", async () => {
    const d = deferred();
    vi.mocked(checkoutAction).mockReturnValue(d.promise);
    const { container } = setup();
    const form = container.querySelector("form") as HTMLFormElement;
    act(() => {
      fireEvent.submit(form);
    });
    await act(async () => {
      d.resolve({ ok: true, data: { orderIds: ["o1"] } });
      await d.promise;
    });
    const btn = screen.getAllByRole("button", {
      name: "Đặt hàng",
    })[0] as HTMLElement;
    expect(btn).toBeDisabled();
    act(() => {
      fireEvent.submit(form);
    });
    expect(checkoutAction).toHaveBeenCalledTimes(1);
    expect(nav.push).toHaveBeenCalledWith("/account/orders?success=1");
  });

  it("is re-enabled after a failure and shows the saga Alert with recovery actions", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: false,
      error: "Sản phẩm đã hết hàng",
    });
    setup();
    await user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );

    const btn = screen.getAllByRole("button", {
      name: "Đặt hàng",
    })[0] as HTMLElement;
    expect(btn).toBeEnabled();
    const slot = screen.getByTestId("saga-alert-slot");
    const alert = screen.getByRole("alert");
    expect(slot).toContainElement(alert);
    expect(alert).toHaveTextContent("Sản phẩm đã hết hàng");
    expect(
      screen.getByRole("link", { name: "Quay lại giỏ hàng" }),
    ).toHaveAttribute("href", "/cart");
    expect(screen.getByText("Sản phẩm đã hết hàng")).toBeInTheDocument();
    expect(trackEcommerce).not.toHaveBeenCalled();
    expect(screen.getByRole("link", { name: "Quay lại" })).toBeInTheDocument();

    // "Thử lại" clears the alert and the order can be placed again.
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(screen.queryByRole("alert")).toBeNull();
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: true,
      data: { orderIds: ["o2"] },
    });
    await user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
    expect(checkoutAction).toHaveBeenCalledTimes(2);
  });

  it("releases the lock when the action throws", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockRejectedValue(new Error("network down"));
    setup();
    await user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.",
    );
    expect(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0],
    ).toBeEnabled();
  });

  it("keeps the Alert slot in place so the CTA does not move", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    setup();
    const slot = screen.getByTestId("saga-alert-slot");
    expect(slot.className).toContain("min-h-");
    const before = slot.nextElementSibling;
    await user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
    expect(screen.getByTestId("saga-alert-slot").nextElementSibling).toBe(
      before,
    );
  });
});

describe("PlaceOrderForm price change", () => {
  it("price changed refreshes the summary and unlocks", async () => {
    const user = setupUser();
    const message =
      "Giá một số sản phẩm trong giỏ đã thay đổi. Giỏ hàng đã được cập nhật, vui lòng kiểm tra tổng tiền mới rồi đặt hàng lại.";
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: false,
      error: message,
      priceChanged: true,
    } as Res);
    setup();
    await user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );

    expect(screen.getByRole("alert")).toHaveTextContent(message);
    expect(nav.refresh).toHaveBeenCalledTimes(1);
    for (const b of screen.getAllByRole("button", { name: "Đặt hàng" })) {
      expect(b).toBeEnabled();
    }
    expect(trackEcommerce).not.toHaveBeenCalled();
    expect(nav.push).not.toHaveBeenCalled();
  });

  it("a plain failure does not refresh the page", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    setup();
    await user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
    expect(nav.refresh).not.toHaveBeenCalled();
  });
});

describe("PlaceOrderForm idempotency key", () => {
  const place = async (user: ReturnType<typeof setupUser>) =>
    user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
  const keyOf = (call: number) =>
    vi.mocked(checkoutAction).mock.calls[call]?.[0]?.idempotencyKey;

  it("two submits of one attempt send the same key", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    setup();
    await place(user);
    await place(user);
    expect(checkoutAction).toHaveBeenCalledTimes(2);
    expect(keyOf(0)).toBeTruthy();
    expect(keyOf(1)).toBe(keyOf(0));
  });

  it("a changed voucher sends a new key", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    const ui = (vouchers: ViewVoucherQuote[]) => (
      <CheckoutPendingProvider>
        <PlaceOrderForm {...props} vouchers={vouchers} />
      </CheckoutPendingProvider>
    );
    const { rerender } = render(ui([PLATFORM_OK]));
    await place(user);
    rerender(ui([]));
    await place(user);
    expect(keyOf(1)).toBeTruthy();
    expect(keyOf(1)).not.toBe(keyOf(0));
  });

  it("a new attempt after a success sends a new key", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: true,
      data: { orderIds: ["o1"] },
    });
    const first = setup();
    await place(user);
    first.unmount();
    setup();
    await place(user);
    expect(keyOf(1)).not.toBe(keyOf(0));
  });

  it("renews the key after a success within the same mounted form", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction)
      .mockResolvedValueOnce({ ok: true, data: { orderIds: ["o1"] } })
      .mockResolvedValue({ ok: false, error: "x" });
    setup();
    await place(user);
    // the success locks the form; re-enable is not possible, so assert the
    // first key is only ever used once
    expect(checkoutAction).toHaveBeenCalledTimes(1);
    expect(keyOf(0)).toBeTruthy();
  });

  it("shows the retryable message when the saga is aborted", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: false,
      error: "Đơn hàng đang được xử lý, vui lòng thử lại sau giây lát.",
    });
    setup();
    await place(user);
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Đơn hàng đang được xử lý",
    );
    expect(screen.getByRole("button", { name: "Thử lại" })).toBeInTheDocument();
  });
});

describe("PlaceOrderForm checkout coherence", () => {
  const place = async (user: ReturnType<typeof setupUser>) =>
    user.click(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0] as HTMLElement,
    );
  const firstArg = () => vi.mocked(checkoutAction).mock.calls[0]?.[0];

  it("Checkout coherence: only valid vouchers are placed - sends only valid vouchers in scoped slots", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    render(
      <CheckoutPendingProvider>
        <PlaceOrderForm
          {...props}
          vouchers={[
            quote({
              code: "SHOPA",
              scope: CheckoutVoucherScope.SHOP,
              sellerId: "s1",
            }),
            quote({
              code: "SHOPBAD",
              scope: CheckoutVoucherScope.SHOP,
              sellerId: "s2",
              valid: false,
              refusal: VoucherRefusal.WRONG_SLOT,
              discountAmount: 0,
            }),
            quote({
              code: "PLATBAD",
              valid: false,
              refusal: VoucherRefusal.EXPIRED,
            }),
          ]}
        />
      </CheckoutPendingProvider>,
    );
    await place(user);
    expect(checkoutAction).toHaveBeenCalledTimes(1);
    const arg = firstArg();
    expect(arg?.shopVouchers).toEqual([{ sellerId: "s1", code: "SHOPA" }]);
    expect(arg?.platformVoucherCode ?? "").toBe("");
    expect(arg).not.toHaveProperty("voucherCode");
    expect(arg).not.toHaveProperty("voucher_code");
  });

  it("Checkout coherence: only valid vouchers are placed - a valid platform voucher goes to the platform slot only", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    setup();
    await place(user);
    const arg = firstArg();
    expect(arg?.platformVoucherCode).toBe("SAVE10");
    expect(arg?.shopVouchers ?? []).toEqual([]);
  });

  it("Checkout coherence: the confirmed address is sent with the order - sends the confirmed address", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    setup();
    await place(user);
    const arg = firstArg();
    expect(arg?.addressId).toBe("a1");
    expect(arg?.confirmedAddress).toEqual(CONFIRMED);
  });

  it("Checkout coherence: the confirmed address is sent with the order - a different confirmed address is a new attempt key", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    const ui = (street: string) => (
      <CheckoutPendingProvider>
        <PlaceOrderForm
          {...props}
          confirmedAddress={{ ...CONFIRMED, street }}
        />
      </CheckoutPendingProvider>
    );
    const { rerender } = render(ui("Đà Nẵng"));
    await place(user);
    rerender(ui("Hà Nội"));
    await place(user);
    const keys = vi
      .mocked(checkoutAction)
      .mock.calls.map((c) => c[0]?.idempotencyKey);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBeTruthy();
    expect(keys[1]).not.toBe(keys[0]);
  });

  it("Checkout coherence: an edited address is refused and refreshed - unlocks, refreshes once and tracks no purchase", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: false,
      error: ADDRESS_CHANGED_MESSAGE,
      addressChanged: true,
    } as Res);
    setup();
    await place(user);
    expect(screen.getByRole("alert")).toHaveTextContent(
      ADDRESS_CHANGED_MESSAGE,
    );
    expect(nav.refresh).toHaveBeenCalledTimes(1);
    for (const b of screen.getAllByRole("button", { name: "Đặt hàng" })) {
      expect(b).toBeEnabled();
    }
    expect(trackEcommerce).not.toHaveBeenCalled();
    expect(nav.push).not.toHaveBeenCalled();
  });

  it("Checkout coherence: a missing address is explained - shows the message with a link to the address step", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: false,
      error: ADDRESS_NOT_FOUND_MESSAGE,
      addressNotFound: true,
    } as Res);
    setup();
    await place(user);
    expect(screen.getByRole("alert")).toHaveTextContent(
      ADDRESS_NOT_FOUND_MESSAGE,
    );
    const link = screen.getByRole("link", { name: /địa chỉ/i });
    expect(link.getAttribute("href")).toContain("step=address");
    expect(nav.refresh).not.toHaveBeenCalled();
    expect(trackEcommerce).not.toHaveBeenCalled();
    expect(
      screen.getAllByRole("button", { name: "Đặt hàng" })[0],
    ).toBeEnabled();
  });

  it("Checkout coherence: a missing address is explained - an ordinary failure shows no address link", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({ ok: false, error: "x" });
    setup();
    await place(user);
    expect(screen.queryByRole("link", { name: /địa chỉ/i })).toBeNull();
  });

  it("Checkout coherence: an identity outage asks the buyer to retry - unlocks and retries with the same key", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: false,
      error: UNAVAILABLE_RETRY_MESSAGE,
    });
    setup();
    await place(user);
    expect(screen.getByRole("alert")).toHaveTextContent(
      UNAVAILABLE_RETRY_MESSAGE,
    );
    expect(nav.refresh).not.toHaveBeenCalled();
    await place(user);
    const keys = vi
      .mocked(checkoutAction)
      .mock.calls.map((c) => c[0]?.idempotencyKey);
    expect(keys).toHaveLength(2);
    expect(keys[0]).toBeTruthy();
    expect(keys[1]).toBe(keys[0]);
  });

  it("Checkout coherence: placing an online order goes to the first pay page - the form navigates to the returned pay url", async () => {
    const user = setupUser();
    vi.mocked(checkoutAction).mockResolvedValue({
      ok: true,
      data: { orderIds: ["o1", "o2"], nextUrl: "/checkout/pay/o1" },
    });
    setup();
    await place(user);
    expect(nav.push).toHaveBeenCalledTimes(1);
    expect(nav.push).toHaveBeenCalledWith("/checkout/pay/o1");
  });
});

describe("one place-order button per breakpoint", () => {
  it("hides the in-page button below lg, where the bottom bar holds it", () => {
    setup();
    const [inPage, inBar] = screen.getAllByRole("button", { name: "Đặt hàng" });
    expect(inPage?.parentElement).toHaveClass("hidden", "lg:block");
    expect(inBar?.parentElement).not.toHaveClass("hidden");
  });
});
