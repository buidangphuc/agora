import { violations } from "@fe-platform/ui/testing/axe";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { redirect } from "next/navigation";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { createAdjustmentAction } from "@/features/finance/adjustmentActions";
import { type DebtRow, listSellerDebts } from "@/lib/gateway/debts";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { SellerDebtCause } from "@fe-platform/contract/platform/payment/v1/payment_pb";

import DebtsPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/debts", () => ({ listSellerDebts: vi.fn() }));
vi.mock("@/features/finance/adjustmentActions", () => ({
  createAdjustmentAction: vi.fn(),
  walletNowAction: vi.fn(),
  furtherItemsAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const debt = (id: string, over: Partial<DebtRow> = {}): DebtRow => ({
  id,
  sellerId: `s-${id}`,
  amount: 20000,
  peak: 35000,
  cause: SellerDebtCause.REFUND,
  orderId: `o-${id}`,
  openedAt: "2026-12-01T17:30:00.000Z",
  openPayouts: 0,
  ...over,
});
const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "m", name: "m", scopes });

const page = async (sp: Record<string, string> = {}) =>
  (await DebtsPage({
    searchParams: Promise.resolve(sp),
  })) as ReactElement;
const open = async (sp: Record<string, string> = {}) => {
  cleanup();
  return render(await page(sp));
};
const buttons = (name: string) => screen.queryAllByRole("button", { name });

beforeEach(() => {
  vi.clearAllMocks();
  as("wallet.view");
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listSellerDebts).mockResolvedValue({
    status: "ok",
    rows: [debt("1", { openPayouts: 150000 }), debt("2")],
    nextCursor: "c2",
  });
  vi.mocked(createAdjustmentAction).mockResolvedValue({
    ok: true,
    message: "xong",
    settledItems: [],
  });
});
afterEach(cleanup);

describe("DebtsPage", () => {
  it("lists the open debts with cause and age", async () => {
    await open();
    expect(listSellerDebts).toHaveBeenCalledWith("");
    const rows = screen.getAllByRole("row");
    expect(rows).toHaveLength(3);
    for (const text of [
      "s-1",
      "20.000đ",
      "35.000đ",
      "khoản hoàn cho người mua",
      "o-1",
      "ngày",
      "Có yêu cầu rút tiền chưa xong (150.000đ)",
    ]) {
      expect(rows[1]).toHaveTextContent(text);
    }
    expect(rows[2]).not.toHaveTextContent("chưa xong");
    expect(screen.queryByRole("link", { name: "Chờ duyệt" })).toBeNull();
    expect(screen.queryByRole("link", { name: "o-1" })).toBeNull();
    expect(screen.queryAllByRole("button")).toEqual([]);
    expect(screen.getByRole("link", { name: "s-1" })).toHaveAttribute(
      "href",
      "/admin/wallets?seller=s-1",
    );
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/debts?cursor=c2&page=2",
    );
    expect(metadata.referrer).toBe("no-referrer");
    expect(await violations(document.body)).toEqual([]);

    as("wallet.view", "payout.view", "order.view");
    await open({ cursor: "c2" });
    expect(listSellerDebts).toHaveBeenLastCalledWith("c2");
    expect(screen.getByRole("link", { name: "Chờ duyệt" })).toHaveAttribute(
      "href",
      "/admin/payouts?status=pending",
    );
    expect(
      screen.getByRole("link", { name: "Cần chuyển tiền" }),
    ).toHaveAttribute("href", "/admin/payouts?status=processing");
    expect(screen.getByRole("link", { name: "o-1" })).toHaveAttribute(
      "href",
      "/admin/orders/o-1",
    );
  });

  it("disables the write-off while a payout is open", async () => {
    as("wallet.view", "wallet.adjust");
    await open();
    const [first, second] = buttons("Xóa nợ");
    expect(first).toBeDisabled();
    expect(first).toHaveAccessibleDescription(
      "Hãy xử lý yêu cầu rút tiền trước khi xóa nợ.",
    );
    expect(second).toBeEnabled();
    for (const button of buttons("Ghi nhận trả nợ")) {
      expect(button).toBeEnabled();
    }
    expect(buttons("Ghi nhận trả nợ")).toHaveLength(2);
    expect(await violations(document.body)).toEqual([]);
  });

  it("keeps the open correction and its key", async () => {
    as("wallet.view", "wallet.adjust");
    const { rerender } = await open();
    fireEvent.click(buttons("Xóa nợ")[1] as HTMLElement);
    vi.mocked(listSellerDebts).mockResolvedValue({
      status: "ok",
      rows: [],
      nextCursor: "",
    });
    rerender(await page());
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận xóa nợ" }));
    await waitFor(() => expect(createAdjustmentAction).toHaveBeenCalled());
    expect(vi.mocked(createAdjustmentAction).mock.calls[0]?.[0]).toMatchObject({
      sellerId: "s-2",
      amount: 20000,
      expectedBalance: -20000,
      key: expect.any(String),
    });
  });

  it("tells an empty list from a failed read", async () => {
    vi.mocked(listSellerDebts).mockResolvedValue({
      status: "ok",
      rows: [],
      nextCursor: "",
    });
    await open();
    screen.getByText("Không có người bán nào đang nợ.");
    vi.mocked(listSellerDebts).mockResolvedValue({ status: "unavailable" });
    await open();
    screen.getByText("Chưa tải được danh sách nợ.");
    screen.getByRole("button", { name: "Thử lại" });
    expect(screen.queryByText("Không có người bán nào đang nợ.")).toBeNull();
  });

  it("calls nothing without wallet.view or a session", async () => {
    as("admin");
    await open();
    screen.getByText("Không có quyền");
    vi.mocked(getPrincipal).mockReturnValue(null);
    await page();
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/admin/debts")}`,
    );
    expect(listSellerDebts).not.toHaveBeenCalled();
  });
});
