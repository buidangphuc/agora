import { GoodwillReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { UndoChannel } from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { redirect } from "next/navigation";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createGoodwillRefundAction } from "@/features/finance/goodwillActions";
import {
  type PaymentDetail,
  type StatementDetail,
  getOrderStatement,
  getPayment,
} from "@/lib/gateway/payments";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { quoteUndo } from "@/lib/gateway/undos";
import {
  PaymentMethod,
  PaymentRefundSource,
  PaymentStatus,
  ProviderRefundStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import PaymentsPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/payments", () => ({
  getPayment: vi.fn(),
  getOrderStatement: vi.fn(),
}));
vi.mock("@/lib/gateway/undos", () => ({ quoteUndo: vi.fn() }));
vi.mock("@/features/undos/actions", () => ({
  quoteUndoAction: vi.fn(async () => ({
    status: "ok",
    quote: {
      asked: 1000,
      money: 1000,
      xu: 0,
      goods: 0,
      shipping: 0,
      platformVoucher: 0,
      channel: UndoChannel.UNSPECIFIED,
      goodsLeft: 420000,
      shippingLeft: 0,
    },
  })),
}));
vi.mock("@/features/finance/goodwillActions", () => ({
  createGoodwillRefundAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const payment: PaymentDetail = {
  id: "p-1",
  orderId: "o-1",
  buyerId: "buyer-1",
  method: PaymentMethod.MOCK_BANK,
  status: PaymentStatus.PARTIALLY_REFUNDED,
  refundable: true,
  amount: 500000,
  xuAmount: 20000,
  refundedAmount: 100000,
  refundedXu: 0,
  remainder: 420000,
  refunds: [
    {
      id: "r-1",
      source: PaymentRefundSource.SELLER_OR_ADMIN,
      amount: 100000,
      xuAmount: 0,
      createdAt: "2026-12-01T17:30:00.000Z",
      providerStatus: ProviderRefundStatus.SENT,
    },
  ],
};

const statement: StatementDetail = {
  orderId: "o-1",
  sellerId: "seller-1",
  entries: [],
  totals: [],
  net: 380000,
  commissionRatePercent: 5,
  xuCredited: 20000,
  releasedAt: "",
  cash: null,
  otherSellerIds: [],
};

const member = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "m", name: "m", scopes });

const open = async (sp: Record<string, string> = {}) => {
  cleanup();
  const el = await PaymentsPage({ searchParams: Promise.resolve(sp) });
  render(el as ReactElement);
};

beforeEach(() => {
  vi.clearAllMocks();
  member("payment.view", "wallet.view", "user.view");
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(getPayment).mockResolvedValue({ status: "ok", payment });
  vi.mocked(getOrderStatement).mockResolvedValue({ status: "ok", statement });
  vi.mocked(quoteUndo).mockResolvedValue({
    status: "ok",
    quote: {
      asked: 0,
      money: 0,
      xu: 0,
      goods: 0,
      shipping: 0,
      platformVoucher: 0,
      channel: UndoChannel.UNSPECIFIED,
      goodsLeft: 420000,
      shippingLeft: 0,
    },
  });
});
afterEach(cleanup);

const press = async (name: string) => {
  await waitFor(() => {
    const all = screen.getAllByRole("button", { name, hidden: true });
    expect(all[all.length - 1]).toBeEnabled();
  });
  await act(async () => {
    const all = screen.getAllByRole("button", { name, hidden: true });
    fireEvent.click(all[all.length - 1] as HTMLElement);
  });
};

describe("PaymentsPage", () => {
  it("refunds the order of the payment", async () => {
    member("payment.view", "payment.refund");
    vi.mocked(createGoodwillRefundAction).mockResolvedValue({
      ok: true,
      message: "ok",
    });
    await open({ payment: "p-1" });
    await press("Hoàn tiền");
    fireEvent.change(screen.getByLabelText(/Tiền hàng/), {
      target: { value: "1000" },
    });
    fireEvent.change(screen.getByRole("combobox", { hidden: true }), {
      target: { value: String(GoodwillReason.LATE_DELIVERY) },
    });
    fireEvent.change(screen.getByLabelText(/^Ghi chú/), {
      target: { value: "Hàng lỗi" },
    });
    fireEvent.click(
      screen.getByRole("radio", { name: "Người bán", hidden: true }),
    );
    await press("Hoàn tiền");
    await press("Xác nhận hoàn tiền");
    expect(createGoodwillRefundAction).toHaveBeenCalledWith(
      "o-1",
      expect.any(String),
      1000,
      0,
      GoodwillReason.LATE_DELIVERY,
      "Hàng lỗi",
      "seller",
    );
  });

  it.each(["quote unavailable", "quote refused", "payment unavailable"])(
    "keeps the open goodwill form and its id: %s",
    async (failure) => {
      member("payment.view", "payment.refund");
      const NO_ANSWER = "Chưa nhận được kết quả. Vui lòng thử lại.";
      vi.mocked(createGoodwillRefundAction).mockResolvedValue({
        ok: false,
        error: NO_ANSWER,
      });
      const page = async () =>
        (await PaymentsPage({
          searchParams: Promise.resolve({ payment: "p-1" }),
        })) as ReactElement;
      const { rerender } = render(await page());
      await press("Hoàn tiền");
      fireEvent.change(screen.getByLabelText(/Tiền hàng/), {
        target: { value: "1000" },
      });
      fireEvent.change(screen.getByRole("combobox", { hidden: true }), {
        target: { value: String(GoodwillReason.LATE_DELIVERY) },
      });
      fireEvent.change(screen.getByLabelText(/^Ghi chú/), {
        target: { value: "Hàng lỗi" },
      });
      fireEvent.click(
        screen.getByRole("radio", { name: "Người bán", hidden: true }),
      );
      await press("Hoàn tiền");
      await press("Xác nhận hoàn tiền");

      if (failure === "payment unavailable") {
        vi.mocked(getPayment).mockResolvedValue({ status: "unavailable" });
      } else {
        vi.mocked(quoteUndo).mockResolvedValue(
          failure === "quote unavailable"
            ? { status: "unavailable" }
            : {
                status: "refused",
                reason: "ORDER_NOT_REFUNDABLE",
                goodsLeft: 0,
                shippingLeft: 0,
              },
        );
      }
      rerender(await page());

      expect(
        within(screen.getByRole("dialog")).getByText(NO_ANSWER),
      ).toBeInTheDocument();
      await press("Xác nhận hoàn tiền");
      const [first, second] = vi
        .mocked(createGoodwillRefundAction)
        .mock.calls.map((c) => [c[0], c[1]]);
      expect(first?.[0]).toBe("o-1");
      expect(second).toEqual(first);
    },
  );

  it("looks up by order or payment id", async () => {
    await open();
    expect(getPayment).not.toHaveBeenCalled();
    expect(screen.getByLabelText("Mã đơn hàng")).toBeChecked();
    expect(screen.getByLabelText("Mã")).toHaveValue("");

    await open({ order: "o-1" });
    expect(getPayment).toHaveBeenLastCalledWith("order", "o-1");
    for (const text of [
      "o-1",
      "Chuyển khoản Ngân hàng (Demo)",
      "Đã chấp nhận hoàn một phần",
      "500.000đ",
      "20.000đ",
      "100.000đ",
      "Hoàn tiền thiện chí",
      "2026-12-02 00:30",
      "Đang chuyển",
    ]) {
      expect(screen.getAllByText(text).length).toBeGreaterThan(0);
    }
    expect(screen.getByRole("link", { name: "buyer-1" })).toHaveAttribute(
      "href",
      "/admin/users?query=buyer-1",
    );
    expect(screen.queryByRole("button", { name: "Hoàn tiền" })).toBeNull();

    await open({ payment: "p-1" });
    expect(getPayment).toHaveBeenLastCalledWith("payment", "p-1");
    expect(screen.getByLabelText("Mã thanh toán")).toBeChecked();

    vi.mocked(getPayment).mockResolvedValue({ status: "not_found" });
    await open({ payment: "nope" });
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tìm thấy thanh toán.",
    );
    expect(screen.getByRole("button", { name: "Tra cứu" })).toBeVisible();
    expect(getPayment).toHaveBeenCalledTimes(3);
    expect(metadata.referrer).toBe("no-referrer");
  });

  it("turns the form choice into the address", async () => {
    await open({ by: "payment", id: " p 1 " });
    expect(redirect).toHaveBeenCalledWith("/admin/payments?payment=p+1");
    expect(getPayment).not.toHaveBeenCalled();
  });

  it("needs payment.view for the payment and the statement", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open({ order: "o-1" });
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/admin/payments")}`,
    );

    member("wallet.view", "admin");
    await open({ order: "o-1" });
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(getPayment).not.toHaveBeenCalled();
    expect(getOrderStatement).not.toHaveBeenCalled();

    member("payment.view");
    await open({ order: "o-1" });
    expect(screen.getByText("Đã chấp nhận hoàn một phần")).toBeInTheDocument();
    expect(getOrderStatement).toHaveBeenCalledWith("o-1");
    expect(screen.getByText("Quyết toán đơn hàng")).toBeInTheDocument();
    expect(screen.getByText("380.000đ")).toBeInTheDocument();
    expect(screen.getByText("seller-1")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "seller-1" })).toBeNull();
    expect(screen.queryByRole("link", { name: "buyer-1" })).toBeNull();

    member("payment.view", "wallet.view");
    await open({ order: "o-1" });
    expect(screen.getByRole("link", { name: "seller-1" })).toHaveAttribute(
      "href",
      "/admin/wallets?seller=seller-1",
    );
  });

  const NO_PAYMENT = "Đơn này không có thanh toán qua Agora.";
  const NOT_FOUND = "Không tìm thấy thanh toán.";
  const NO_STATEMENT = "Đơn chưa được đối soát vào ví.";
  const FAILED_PAYMENT = "Không tải được thanh toán. Vui lòng thử lại sau.";
  const FAILED_STATEMENT =
    "Chưa tải được đối soát thanh toán. Vui lòng thử lại sau.";
  const NET = "Người bán thực nhận";
  const PAID = "Đã chấp nhận hoàn một phần";

  it.each([
    ["ok", "ok", [PAID, NET]],
    ["ok", "not_found", [PAID, NO_STATEMENT]],
    ["ok", "unavailable", [PAID, FAILED_STATEMENT]],
    ["not_found", "ok", [NO_PAYMENT, NET]],
    ["not_found", "not_found", [NOT_FOUND]],
    ["not_found", "unavailable", [NOT_FOUND, FAILED_STATEMENT]],
    ["unavailable", "ok", [FAILED_PAYMENT, NET]],
    ["unavailable", "not_found", [FAILED_PAYMENT, NO_STATEMENT]],
    ["unavailable", "unavailable", [FAILED_PAYMENT, FAILED_STATEMENT]],
  ] as const)(
    "shows the statement also without a payment: %s, %s",
    async (paid, settled, shown) => {
      if (paid !== "ok") {
        vi.mocked(getPayment).mockResolvedValue({ status: paid });
      }
      if (settled !== "ok") {
        vi.mocked(getOrderStatement).mockResolvedValue({ status: settled });
      }
      await open({ order: "o-1" });
      for (const text of [
        PAID,
        NET,
        NO_PAYMENT,
        NOT_FOUND,
        NO_STATEMENT,
        FAILED_PAYMENT,
        FAILED_STATEMENT,
      ]) {
        const found = screen.queryByText(text);
        if ((shown as readonly string[]).includes(text)) {
          expect(found).toBeInTheDocument();
        } else {
          expect(found).toBeNull();
        }
      }
    },
  );

  it("reads the statement of a payment id only after its payment", async () => {
    await open({ payment: "p-1" });
    expect(getOrderStatement).toHaveBeenCalledWith("o-1");
    expect(screen.getByText("Quyết toán đơn hàng")).toBeInTheDocument();

    for (const status of ["not_found", "unavailable"] as const) {
      vi.mocked(getOrderStatement).mockClear();
      vi.mocked(getPayment).mockResolvedValue({ status });
      await open({ payment: "p-1" });
      expect(getOrderStatement).not.toHaveBeenCalled();
      expect(screen.queryByText("Quyết toán đơn hàng")).toBeNull();
    }
  });

  it("goes to the login when the statement needs a session", async () => {
    vi.mocked(getOrderStatement).mockResolvedValue({
      status: "unauthenticated",
    });
    const el = await PaymentsPage({
      searchParams: Promise.resolve({ order: "o-1" }),
    });
    expect(el).toBeNull();
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/admin/payments")}`,
    );
  });

  it("offers a refund only with payment.refund as the quote answers", async () => {
    const button = () => screen.queryByRole("button", { name: "Hoàn tiền" });
    member("payment.view", "payment.refund");
    await open({ order: "o-1" });
    expect(quoteUndo).toHaveBeenLastCalledWith({
      orderId: "o-1",
      goods: 0,
      shipping: 0,
    });
    expect(button()).toBeVisible();

    member("payment.view", "payment.refund", "order.view");
    await open({ order: "o-1" });
    expect(button()).toBeNull();
    expect(screen.getByRole("link", { name: "Hoàn tiền" })).toHaveAttribute(
      "href",
      "/admin/orders/o-1",
    );

    vi.mocked(quoteUndo).mockResolvedValue({
      status: "refused",
      reason: "ORDER_NOT_REFUNDABLE",
      goodsLeft: 0,
      shippingLeft: 0,
    });
    await open({ order: "o-1" });
    expect(button()).toBeNull();
    expect(screen.queryByRole("link", { name: "Hoàn tiền" })).toBeNull();

    vi.mocked(quoteUndo).mockResolvedValue({ status: "unavailable" });
    await open({ order: "o-1" });
    expect(button()).toBeNull();
    expect(
      screen.getByText("Chưa tính được số tiền hoàn."),
    ).toBeInTheDocument();

    vi.mocked(quoteUndo).mockClear();
    member("payment.view");
    await open({ order: "o-1" });
    expect(quoteUndo).not.toHaveBeenCalled();
  });
});
