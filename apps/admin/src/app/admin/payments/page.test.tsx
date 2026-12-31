import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { redirect } from "next/navigation";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createGoodwillRefundAction } from "@/features/finance/goodwillActions";
import {
  type PaymentDetail,
  getPayment,
  getSettlement,
} from "@/lib/gateway/payments";
import { getPrincipal, getToken } from "@/lib/gateway/session";

import PaymentsPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({ redirect: vi.fn(), notFound: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/payments", () => ({
  getPayment: vi.fn(),
  getSettlement: vi.fn(),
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
  methodText: "Chuyển khoản Ngân hàng (Demo)",
  statusText: "Đã hoàn một phần",
  refundable: true,
  amount: 500000,
  xuAmount: 20000,
  refundedAmount: 100000,
  refundedXu: 0,
  remainder: 420000,
  refunds: [
    {
      id: "r-1",
      sourceText: "Người bán hoặc nhân viên",
      amount: 100000,
      xuAmount: 0,
      reason: "Hàng lỗi",
      createdAt: "2026-12-01T17:30:00.000Z",
      providerText: "Đang chuyển",
    },
  ],
};

const settlement = {
  credited: 500000,
  commission: 25000,
  commissionReversed: 5000,
  refundDeducted: 100000,
  platformVoucherClawback: 0,
  xuCredited: 20000,
  xuClawback: 0,
  compensation: 0,
  net: 380000,
  commissionRatePercent: 5,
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
  vi.mocked(getSettlement).mockResolvedValue({ status: "ok", settlement });
});
afterEach(cleanup);

const press = (name: string) =>
  act(async () => {
    const all = screen.getAllByRole("button", { name, hidden: true });
    fireEvent.click(all[all.length - 1] as HTMLElement);
  });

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
    fireEvent.change(screen.getByLabelText(/Lý do/), {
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
      "Hàng lỗi",
      "seller",
    );
  });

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
      "Đã hoàn một phần",
      "₫500.000",
      "₫20.000",
      "Hàng lỗi",
      "Người bán hoặc nhân viên",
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

  it("needs payment.view and shows the settlement only with wallet.view", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open({ order: "o-1" });
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/admin/payments")}`,
    );

    member("wallet.view", "admin");
    await open({ order: "o-1" });
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(getPayment).not.toHaveBeenCalled();
    expect(getSettlement).not.toHaveBeenCalled();

    member("payment.view");
    await open({ order: "o-1" });
    expect(screen.getByText("Đã hoàn một phần")).toBeInTheDocument();
    expect(screen.queryByText("Quyết toán đơn hàng")).toBeNull();
    expect(screen.queryByRole("link", { name: "buyer-1" })).toBeNull();
    expect(getSettlement).not.toHaveBeenCalled();

    member("payment.view", "wallet.view");
    await open({ order: "o-1" });
    expect(getSettlement).toHaveBeenCalledWith("o-1");
    expect(screen.getByText("Quyết toán đơn hàng")).toBeInTheDocument();
    expect(screen.getByText("₫380.000")).toBeInTheDocument();
  });

  it("offers a refund only with payment.refund on money left", async () => {
    member("payment.view", "payment.refund");
    await open({ order: "o-1" });
    expect(screen.getByRole("button", { name: "Hoàn tiền" })).toBeVisible();
    for (const change of [{ remainder: 0 }, { refundable: false }]) {
      vi.mocked(getPayment).mockResolvedValue({
        status: "ok",
        payment: { ...payment, ...change },
      });
      await open({ order: "o-1" });
      expect(screen.queryByRole("button", { name: "Hoàn tiền" })).toBeNull();
    }
  });
});
