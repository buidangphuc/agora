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

import {
  createAdjustmentAction,
  furtherItemsAction,
} from "@/features/finance/adjustmentActions";
import { adjustmentsHref } from "@/features/finance/domain/financeParams";
import { listOpenItems } from "@/lib/gateway/reconciliationItems";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import {
  type LedgerRow,
  getSellerBalance,
  listSellerLedger,
} from "@/lib/gateway/wallets";
import {
  ReconciliationRule,
  SellerDebtCause,
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import WalletsPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/reconciliationItems", () => ({
  listOpenItems: vi.fn(),
}));
vi.mock("@/features/finance/adjustmentActions", () => ({
  createAdjustmentAction: vi.fn(),
  walletNowAction: vi.fn(),
  furtherItemsAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/wallets", () => ({
  getSellerBalance: vi.fn(),
  listSellerLedger: vi.fn(),
}));

const entry = (id: string): LedgerRow => ({
  id,
  type: WalletTransactionType.ORDER_SETTLEMENT,
  status: WalletEntryStatus.COMPLETED,
  amount: 1000,
  referenceId: `ref-${id}`,
  createdAt: "2026-12-01T17:30:00.000Z",
  batchId: "",
  orderId: "",
  batchAmount: 1000,
});

const page = async (sp: Record<string, string> = {}) =>
  (await WalletsPage({
    searchParams: Promise.resolve(sp),
  })) as ReactElement;

const open = async (sp: Record<string, string> = {}) => {
  cleanup();
  return render(await page(sp));
};

const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "m", name: "m", scopes });
const balanceOf = (balance: number, debt = true) =>
  vi.mocked(getSellerBalance).mockResolvedValue({
    status: "ok",
    balance,
    withdrawable: 0,
    held: 0,
    heldForRulings: 0,
    debt: debt
      ? {
          cause: SellerDebtCause.REFUND,
          orderId: "o-7",
          openedAt: "2026-12-01T17:30:00.000Z",
        }
      : null,
  });
const oneLine = () =>
  vi.mocked(listSellerLedger).mockResolvedValue({
    status: "ok",
    rows: [
      { ...entry("e1"), batchId: "sale:o-1", orderId: "o-1" },
      entry("e2"),
    ],
    nextCursor: "",
  });
const buttons = (name: string) => screen.queryAllByRole("button", { name });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "m",
    name: "m",
    scopes: ["wallet.view"],
  });
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listOpenItems).mockResolvedValue({
    status: "ok",
    nextCursor: "",
    rows: [
      {
        item: { rule: ReconciliationRule.UNDO_BATCH, subjectId: "o-9/u-9" },
        sellerId: "s-1",
        orderId: "o-9",
        proposedAmount: -1000,
        bookingMissing: false,
        compareAgain: false,
        accountErased: false,
        otherItemFirst: false,
        firstSeen: "2026-12-01T17:30:00.000Z",
      },
    ],
  });
  vi.mocked(furtherItemsAction).mockResolvedValue({ ok: true, items: [] });
  vi.mocked(createAdjustmentAction).mockResolvedValue({
    ok: true,
    message: "xong",
    settledItems: [],
  });
  vi.mocked(getSellerBalance).mockResolvedValue({
    status: "ok",
    balance: -5000,
    withdrawable: 7000,
    held: 3000,
    heldForRulings: 0,
    debt: null,
  });
  vi.mocked(listSellerLedger).mockImplementation(async (_seller, cursor) =>
    cursor
      ? { status: "ok", rows: [entry("e21")], nextCursor: "" }
      : {
          status: "ok",
          rows: Array.from({ length: 20 }, (_, i) => entry(`e${i + 1}`)),
          nextCursor: "c2",
        },
  );
});
afterEach(cleanup);

describe("WalletsPage", () => {
  it("shows balance and ledger of one seller", async () => {
    await open();
    expect(getSellerBalance).not.toHaveBeenCalled();
    expect(listSellerLedger).not.toHaveBeenCalled();
    expect(screen.getByLabelText("Mã người bán")).toHaveValue("");

    await open({ seller: "s-1" });
    expect(getSellerBalance).toHaveBeenCalledWith("s-1");
    expect(listSellerLedger).toHaveBeenCalledWith("s-1", "");
    for (const text of ["-5.000đ", "7.000đ", "3.000đ"]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
    expect(screen.getAllByRole("row")).toHaveLength(21);
    expect(screen.getAllByText("Thanh toán đơn hàng")).toHaveLength(20);
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/wallets?seller=s-1&cursor=c2&page=2",
    );

    await open({ seller: "s-1", cursor: "c2" });
    expect(screen.getAllByRole("row")).toHaveLength(2);
    expect(screen.getByText("ref-e21")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
    expect(metadata.referrer).toBe("no-referrer");
  });

  it("keeps the part that loaded", async () => {
    vi.mocked(listSellerLedger).mockResolvedValue({ status: "unavailable" });
    await open({ seller: "s-1" });
    expect(screen.getByText("7.000đ")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được lịch sử giao dịch",
    );

    vi.mocked(getSellerBalance).mockResolvedValue({ status: "unavailable" });
    vi.mocked(listSellerLedger).mockResolvedValue({
      status: "ok",
      rows: [entry("e1")],
      nextCursor: "",
    });
    await open({ seller: "s-1" });
    expect(screen.getByRole("alert")).toHaveTextContent("Không tải được số dư");
    expect(screen.queryByText("0đ")).toBeNull();
    expect(screen.getByText("ref-e1")).toBeInTheDocument();
  });

  it("calls nothing without wallet.view or a session", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u",
      name: "u",
      scopes: ["admin"],
    });
    await open({ seller: "s-1" });
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open({ seller: "s-1" });
    expect(redirect).toHaveBeenCalledWith(
      `/login?returnUrl=${encodeURIComponent("/admin/wallets")}`,
    );
    expect(getSellerBalance).not.toHaveBeenCalled();
    expect(listSellerLedger).not.toHaveBeenCalled();
  });

  it("shows the debt with its cause", async () => {
    as("wallet.view", "order.view");
    balanceOf(-20000);
    await open({ seller: "s-1" });
    expect(document.body).toHaveTextContent(
      "Đang nợ 20.000đ từ 2026-12-02: khoản hoàn cho người mua.",
    );
    expect(screen.getByRole("link", { name: "o-7" })).toHaveAttribute(
      "href",
      "/admin/orders/o-7",
    );
    balanceOf(-20000, false);
    await open({ seller: "s-1" });
    expect(document.body).toHaveTextContent(
      "Đang nợ 20.000đ. Chưa tải được lý do.",
    );
    balanceOf(0, false);
    await open({ seller: "s-1" });
    expect(document.body).not.toHaveTextContent("Đang nợ");
    vi.mocked(getSellerBalance).mockResolvedValue({ status: "unavailable" });
    await open({ seller: "s-1" });
    screen.getByText(/Không tải được số dư/);
    expect(document.body).not.toHaveTextContent("Đang nợ");
  });

  it("names the part that waits for a ruling", async () => {
    const wallet = (heldForRulings: number) =>
      vi.mocked(getSellerBalance).mockResolvedValue({
        status: "ok",
        balance: 369517,
        withdrawable: 224710,
        held: 144807,
        heldForRulings,
        debt: null,
      });
    wallet(75290);
    const ruled = await open({ seller: "s-1" });
    expect(screen.getByText("Đang giữ").parentElement).toHaveTextContent(
      "144.807đ",
    );
    expect(
      screen.getByText("Trong đó 75.290đ chờ trả tiền mặt theo phán quyết."),
    ).toBeInTheDocument();
    expect(await violations(ruled.container)).toEqual([]);

    wallet(0);
    await open({ seller: "s-1" });
    expect(screen.getByText("144.807đ")).toBeInTheDocument();
    expect(document.body).not.toHaveTextContent("phán quyết");

    vi.mocked(getSellerBalance).mockResolvedValue({ status: "unavailable" });
    await open({ seller: "s-1" });
    expect(screen.getByRole("alert")).toHaveTextContent("Không tải được số dư");
    expect(document.body).not.toHaveTextContent("phán quyết");
  });

  it("draws no correction without wallet.adjust", async () => {
    balanceOf(-20000);
    oneLine();
    await open({ seller: "s-1" });
    expect(screen.queryAllByRole("button").map((b) => b.textContent)).toEqual([
      "Xem ví",
    ]);
    expect(screen.queryByRole("link", { name: /Các điều chỉnh/ })).toBeNull();

    as("wallet.view", "wallet.adjust");
    await open({ seller: "s-1" });
    expect(buttons("Sửa dòng này")).toHaveLength(1);
    expect(buttons("Ghi nhận trả nợ")).toHaveLength(1);
    expect(buttons("Xóa nợ")).toHaveLength(1);
    expect(
      screen.getByRole("link", { name: "Các điều chỉnh của ví này" }),
    ).toHaveAttribute("href", "/admin/adjustments?seller=s-1");
    expect(await violations(document.body)).toEqual([]);
    balanceOf(0, false);
    await open({ seller: "s-1" });
    expect(buttons("Ghi nhận trả nợ")).toHaveLength(1);
    expect(buttons("Xóa nợ")).toHaveLength(0);
  });

  it("shows the open items of the seller only with wallet.adjust", async () => {
    await open({ seller: "s-1" });
    expect(listOpenItems).not.toHaveBeenCalled();
    expect(screen.queryByText("o-9/u-9")).toBeNull();

    as("wallet.view", "wallet.adjust");
    await open({ seller: "s-1" });
    expect(listOpenItems).toHaveBeenCalledWith({ sellerId: "s-1" }, "");
    screen.getByText("o-9/u-9");
    expect(buttons("Sửa sai lệch")).toHaveLength(1);
    expect(
      screen.queryByRole("link", { name: "Xem thêm sai lệch" }),
    ).toBeNull();
    vi.mocked(listOpenItems).mockResolvedValue({
      status: "ok",
      rows: [],
      nextCursor: "c21",
    });
    await open({ seller: "s-1" });
    const more = screen
      .getByRole("link", { name: "Xem thêm sai lệch" })
      .getAttribute("href");
    expect(more).toBe(
      adjustmentsHref({ seller: "s-1", cursor: "", items: "c21" }),
    );
    vi.mocked(listOpenItems).mockResolvedValue({ status: "unavailable" });
    await open({ seller: "s-1" });
    screen.getByText("Chưa tải được các sai lệch.");
    expect(screen.getAllByRole("row")).toHaveLength(21);
  });

  it("keeps the open correction and its key", async () => {
    as("wallet.view", "wallet.adjust");
    balanceOf(-20000);
    oneLine();
    const { rerender } = await open({ seller: "s-1" });
    fireEvent.click(buttons("Sửa dòng này")[0] as HTMLElement);
    vi.mocked(getSellerBalance).mockResolvedValue({ status: "unavailable" });
    vi.mocked(listSellerLedger).mockResolvedValue({ status: "unavailable" });
    rerender(await page({ seller: "s-1" }));
    expect(screen.getByLabelText("Số tiền (đồng)")).toHaveValue("1000");
    fireEvent.click(screen.getByRole("button", { name: "Tiếp tục" }));
    fireEvent.click(
      screen.getByRole("button", { name: "Xác nhận điều chỉnh" }),
    );
    await waitFor(() => expect(createAdjustmentAction).toHaveBeenCalled());
    expect(vi.mocked(createAdjustmentAction).mock.calls[0]?.[0]).toMatchObject({
      batchId: "sale:o-1",
      amount: -1000,
      expectedBalance: -20000,
      key: expect.any(String),
    });
  });
});
