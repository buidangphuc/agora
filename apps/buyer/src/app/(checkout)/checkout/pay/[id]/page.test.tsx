import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import type { ViewOrder } from "@/lib/gateway/orders";
import {
  getOrder,
  listBuyerOrders,
  listBuyerOrdersResult,
} from "@/lib/gateway/orders";
import type { ViewPaymentTransaction } from "@/lib/gateway/payment";
import { getPayment } from "@/lib/gateway/payment";
import { getPrincipal } from "@/lib/gateway/session";
import { setupUser } from "@/test/user";
import {
  CancelReason,
  OrderStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  PaymentMethod,
  PaymentStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { buyerCancelText } from "@fe-platform/contract/views/cancelReasons";

import { startPaymentAction } from "@/features/payment/actions";
import PaymentNotFound from "../not-found";
import PayLayout from "./layout";
import PaymentLoading from "./loading";
import PayPage from "./page";

class Signal extends Error {}
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
  redirect: (url: string) => {
    throw new Signal(`redirect:${url}`);
  },
  notFound: () => {
    throw new Signal("notFound");
  },
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({
  getOrder: vi.fn(),
  listBuyerOrders: vi.fn(),
  listBuyerOrdersResult: vi.fn(),
}));
vi.mock("@/lib/gateway/payment", () => ({ getPayment: vi.fn() }));
vi.mock("@/features/payment/actions", () => ({
  startPaymentAction: vi.fn(),
  readAttemptAction: vi.fn(),
}));

const FUTURE = "2999-01-01T00:00:00.000Z";
const PAST = "2000-01-01T00:00:00.000Z";

function order(status: OrderStatus, extra: Partial<ViewOrder> = {}): ViewOrder {
  return {
    id: "order-12345678",
    status,
    totalAmount: 330000,
    xuAmount: 0,
    orderValue: 330000,
    paymentMethod: PaymentMethod.MOCK_MOMO,
    paymentMethodText: "Ví điện tử (Demo)",
    paymentDueAt: FUTURE,
    cancelReason: CancelReason.UNSPECIFIED,
    ...extra,
  } as ViewOrder;
}

const payButton = () => screen.queryByRole("button", { name: "Thanh toán" });

function noPaymentCalls() {
  expect(getPayment).not.toHaveBeenCalled();
  expect(startPaymentAction).not.toHaveBeenCalled();
  expect(payButton()).toBeNull();
}

async function paidOrders() {
  await setupUser().click(screen.getByRole("button", { name: "Thanh toán" }));
  return vi.mocked(startPaymentAction).mock.calls[0]?.[0];
}

function tx(status: PaymentStatus): ViewPaymentTransaction {
  return {
    id: "tx1",
    orderId: "order-12345678",
    amount: 330000,
    currency: "VND",
    method: PaymentMethod.MOCK_MOMO,
    methodText: "Ví điện tử (Demo)",
    status,
  } as ViewPaymentTransaction;
}

async function outcome(id = "order-12345678") {
  try {
    render(await PayPage({ params: Promise.resolve({ id }) }));
    return null;
  } catch (e) {
    if (e instanceof Signal) return e.message;
    throw e;
  }
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({ id: "u1", name: "U", scopes: [] });
  vi.mocked(getOrder).mockResolvedValue(order(OrderStatus.PENDING));
  vi.mocked(getPayment).mockResolvedValue(tx(PaymentStatus.PENDING));
  vi.mocked(startPaymentAction).mockResolvedValue({ ok: false, error: "x" });
  setSiblings([]);
});

function setSiblings(orders: ViewOrder[]) {
  vi.mocked(listBuyerOrders).mockResolvedValue(orders);
  vi.mocked(listBuyerOrdersResult).mockResolvedValue({ ok: true, orders });
}

function noGatewayCalls() {
  expect(getOrder).not.toHaveBeenCalled();
  expect(getPayment).not.toHaveBeenCalled();
  expect(startPaymentAction).not.toHaveBeenCalled();
}

describe("/checkout/pay/[id]", () => {
  it("redirects a signed-out visitor to /login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    expect(await outcome()).toBe(
      "redirect:/login?returnUrl=%2Fcheckout%2Fpay%2Forder-12345678",
    );
  });

  it("calls notFound for an unknown order", async () => {
    vi.mocked(getOrder).mockResolvedValue(null);
    expect(await outcome("does-not-exist")).toBe("notFound");
  });

  it("an order without a transaction can be paid", async () => {
    vi.mocked(getPayment).mockResolvedValue(null);
    expect(await outcome()).toBeNull();
    expect(screen.getByText("330.000")).toBeInTheDocument();
    expect(payButton()).toBeEnabled();
    expect(startPaymentAction).not.toHaveBeenCalled();
    expect(await paidOrders()).toEqual(["order-12345678"]);
  });

  it("a failed payment keeps the order and can be tried again", async () => {
    vi.mocked(getPayment).mockResolvedValue(tx(PaymentStatus.FAILED));
    await outcome();
    expect(screen.getByText(/Đơn hàng vẫn được giữ đến/)).toBeInTheDocument();
    expect(payButton()).toBeEnabled();
  });

  it("no false cancellation claim", async () => {
    vi.mocked(getPayment).mockResolvedValue(tx(PaymentStatus.FAILED));
    await outcome();
    const text = document.body.textContent ?? "";
    expect(text.toLowerCase()).not.toContain("đơn hàng đã bị hủy");
    expect(text.toLowerCase()).not.toContain("hoàn tác");
  });

  it("expired order shows the expiry message", async () => {
    vi.mocked(getOrder).mockResolvedValue(
      order(OrderStatus.CANCELLED, {
        cancelReason: CancelReason.PAYMENT_EXPIRED,
      }),
    );
    const first = render(
      await PayPage({
        params: Promise.resolve({ id: "order-12345678" }),
      }),
    );
    expect(
      screen.getByText("Đơn hàng đã hết hạn thanh toán"),
    ).toBeInTheDocument();
    noPaymentCalls();
    first.unmount();

    vi.mocked(getOrder).mockResolvedValue(
      order(OrderStatus.PENDING, { paymentDueAt: PAST }),
    );
    await outcome();
    expect(
      screen.getByText("Đơn hàng đã hết hạn thanh toán"),
    ).toBeInTheDocument();
    noPaymentCalls();
  });

  it("cod order offers no online payment", async () => {
    vi.mocked(getOrder).mockResolvedValue(
      order(OrderStatus.PENDING, {
        paymentMethod: PaymentMethod.COD,
        paymentMethodText: "Thanh toán khi nhận hàng (COD)",
      }),
    );
    await outcome();
    expect(
      screen.getByText("Đơn hàng thanh toán khi nhận hàng"),
    ).toBeInTheDocument();
    noPaymentCalls();
  });

  it("unreadable order makes no payment call", async () => {
    vi.mocked(getOrder).mockResolvedValue(null);
    expect(await outcome("someone-elses")).toBe("notFound");
    expect(getPayment).not.toHaveBeenCalled();
    expect(startPaymentAction).not.toHaveBeenCalled();
  });

  it.each([
    ["PAID", OrderStatus.PAID],
    ["SHIPPED", OrderStatus.SHIPPED],
    ["COMPLETED", OrderStatus.COMPLETED],
  ])(
    "non-pending order renders its state without payment calls (%s)",
    async (_n, status) => {
      vi.mocked(getOrder).mockResolvedValue(order(status));
      expect(await outcome()).toBeNull();
      expect(
        screen.getByText("Đơn hàng đã được thanh toán"),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("link", { name: "Xem đơn hàng" }),
      ).toHaveAttribute("href", "/account/orders/order-12345678");
      expect(screen.getByText("330.000")).toBeInTheDocument();
      expect(screen.getByText("Ví điện tử (Demo)")).toBeInTheDocument();
      noPaymentCalls();
    },
  );

  it("non-pending order renders its state without payment calls (cancelled, changed mind)", async () => {
    vi.mocked(getOrder).mockResolvedValue(
      order(OrderStatus.CANCELLED, {
        cancelReason: CancelReason.CHANGED_MIND,
      }),
    );
    expect(await outcome()).toBeNull();
    expect(screen.getByText("Đơn hàng đã bị hủy")).toBeInTheDocument();
    expect(
      screen.getByText("Tồn kho sản phẩm đã được hoàn lại cho người bán."),
    ).toBeInTheDocument();
    expect(screen.getByText("330.000")).toBeInTheDocument();
    noPaymentCalls();
  });

  it("an order cancelled by an admin failure is explained by its reason", async () => {
    vi.mocked(getOrder).mockResolvedValue(
      order(OrderStatus.CANCELLED, {
        cancelReason: CancelReason.ADMIN_FORCE_FAIL,
      }),
    );
    expect(await outcome()).toBeNull();
    expect(
      screen.getByRole("heading", { name: "Đơn hàng đã bị hủy" }),
    ).toBeInTheDocument();
    expect(screen.getByText("Agora đã hủy đơn hàng này.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Xem đơn hàng" })).toHaveAttribute(
      "href",
      "/account/orders/order-12345678",
    );
    noPaymentCalls();
  });

  it("a cancelled order leads to its money", async () => {
    for (const cancelReason of [
      CancelReason.PARCEL_LOST,
      CancelReason.PAYMENT_EXPIRED,
    ]) {
      vi.mocked(getOrder).mockResolvedValue(
        order(OrderStatus.CANCELLED, {
          cancelReason,
          paidAt: "24/12/2026 09:00",
        }),
      );
      const { unmount } = render(
        await PayPage({
          params: Promise.resolve({ id: "order-12345678" }),
        }),
      );
      expect(
        screen.getByText(buyerCancelText(cancelReason, "vi")),
      ).toBeInTheDocument();
      expect(
        screen.getByRole("link", { name: "Xem đơn hàng" }),
      ).toHaveAttribute("href", "/account/orders/order-12345678");
      expect(document.body.textContent).not.toMatch(/sẽ được hoàn|\d+đ/);
      unmount();
    }
    noPaymentCalls();
  });

  it("a lost parcel is not said to release stock", async () => {
    vi.mocked(getOrder).mockResolvedValue(
      order(OrderStatus.CANCELLED, { cancelReason: CancelReason.PARCEL_LOST }),
    );
    expect(await outcome()).toBeNull();
    expect(screen.queryByText(/tồn kho/i)).toBeNull();
    noPaymentCalls();
  });

  it("shows the summary of a pending order", async () => {
    expect(await outcome()).toBeNull();
    expect(screen.getByText("#order-12")).toBeInTheDocument();
    expect(screen.getByText("Ví điện tử (Demo)")).toBeInTheDocument();
    expect(screen.getByText("330.000")).toBeInTheDocument();
    expect(screen.queryByText(/Đơn hàng vẫn được giữ đến/)).toBeNull();
  });
});

describe("Checkout coherence: pay page", () => {
  it("guest is redirected to login before any payment call", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    expect(await outcome()).toBe(
      "redirect:/login?returnUrl=%2Fcheckout%2Fpay%2Forder-12345678",
    );
    noGatewayCalls();
    let layoutSignal: string | null = null;
    try {
      await PayLayout({
        children: null,
        params: Promise.resolve({ id: "order-12345678" }),
      });
    } catch (e) {
      if (e instanceof Signal) layoutSignal = e.message;
      else throw e;
    }
    expect(layoutSignal).toBe(
      "redirect:/login?returnUrl=%2Fcheckout%2Fpay%2Forder-12345678",
    );
    noGatewayCalls();
  });

  it.each([
    [
      "COD",
      OrderStatus.PENDING,
      { paymentMethod: PaymentMethod.COD },
      "Đơn hàng thanh toán khi nhận hàng",
    ],
    [
      "0 dong",
      OrderStatus.PENDING,
      { paymentMethod: PaymentMethod.NOT_NEEDED },
      "Đơn hàng không cần thanh toán",
    ],
    [
      "CANCELLED",
      OrderStatus.CANCELLED,
      { cancelReason: CancelReason.CHANGED_MIND },
      "Đơn hàng đã bị hủy",
    ],
    ["PAID", OrderStatus.PAID, {}, "Đơn hàng đã được thanh toán"],
  ])(
    "no transaction is created for COD or closed orders (%s)",
    async (_n, status, extra, title) => {
      vi.mocked(getOrder).mockResolvedValue(order(status, extra));
      vi.mocked(getPayment).mockResolvedValue(null);
      expect(await outcome()).toBeNull();
      expect(screen.getByText(title)).toBeInTheDocument();
      noPaymentCalls();
    },
  );

  it.each(["permission", "notfound"])(
    "an order of another buyer is not found and not paid (%s)",
    async () => {
      vi.mocked(getOrder).mockResolvedValue(null);
      expect(await outcome("someone-elses")).toBe("notFound");
      expect(getPayment).not.toHaveBeenCalled();
      expect(startPaymentAction).not.toHaveBeenCalled();
    },
  );

  it("a failed lookup of the other orders still pays this one", async () => {
    vi.mocked(getOrder).mockResolvedValue(
      order(OrderStatus.PENDING, { checkoutId: "c1" }),
    );
    vi.mocked(listBuyerOrdersResult).mockResolvedValue({ ok: false });
    expect(await outcome()).toBeNull();
    expect(await paidOrders()).toEqual(["order-12345678"]);
  });

  it("one payment covers every unpaid order of the checkout", async () => {
    const own = order(OrderStatus.PENDING, { checkoutId: "c1" });
    vi.mocked(getOrder).mockResolvedValue(own);
    const other = (id: string, extra: Partial<ViewOrder> = {}) =>
      order(OrderStatus.PENDING, {
        id,
        checkoutId: "c1",
        totalAmount: 120000,
        ...extra,
      });
    setSiblings([
      own,
      other("o2"),
      other("paid", { status: OrderStatus.PAID }),
      other("elsewhere", { checkoutId: "c2" }),
      other("cod", { paymentMethod: PaymentMethod.COD }),
      other("late", { paymentDueAt: PAST }),
    ]);
    expect(await outcome()).toBeNull();
    expect(screen.getByText("450.000")).toBeInTheDocument();
    expect(screen.getByText("#order-12, #o2")).toBeInTheDocument();
    expect(await paidOrders()).toEqual(["order-12345678", "o2"]);
  });
});

describe("payment route states", () => {
  it("not-found renders a 404 Result linking to /account/orders", () => {
    render(<PaymentNotFound />);
    expect(screen.getByText("404")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Xem đơn hàng" })).toHaveAttribute(
      "href",
      "/account/orders",
    );
  });

  it("loading reserves the summary and payment cards", () => {
    render(<PaymentLoading />);
    const root = screen.getByTestId("payment-skeleton");
    expect(root).toHaveAttribute("aria-busy", "true");
    expect(
      root.querySelectorAll("[data-variant]").length,
    ).toBeGreaterThanOrEqual(4);
  });
});
