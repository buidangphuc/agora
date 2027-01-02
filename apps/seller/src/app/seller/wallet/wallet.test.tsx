import {
  SellerDebtCause,
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  getLastPayoutAccount,
  getWalletBalance,
  listLedgerEntries,
  listPayoutHistory,
} from "@/lib/gateway/payment";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import SellerWalletPage from "./page";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/seller/wallet",
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("NEXT_REDIRECT");
  }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  hasScope: vi.fn(),
}));
vi.mock("@/lib/gateway/payment", () => ({
  getWalletBalance: vi.fn(),
  listLedgerEntries: vi.fn(),
  getLastPayoutAccount: vi.fn(async () => null),
  listPayoutHistory: vi.fn(async () => []),
}));
vi.mock("@/features/seller/actions", () => ({
  requestPayoutAction: vi.fn(),
}));

function entry(
  id: string,
  type: WalletTransactionType,
  amount: number,
  orderId = "",
) {
  return {
    id,
    sellerId: "seller-1",
    type,
    amount,
    status: WalletEntryStatus.COMPLETED,
    createdAt: "01/11/2026",
    orderId,
  };
}

const ledgerPage = (entries: ReturnType<typeof entry>[], nextCursor = "") => ({
  entries,
  nextCursor,
});

async function renderPage(sp: Record<string, string> = {}) {
  const ui = await SellerWalletPage({ searchParams: Promise.resolve(sp) });
  return render(ui);
}

describe("Wallet ledger type labels", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: ["listing.write"],
    } as never);
    vi.mocked(hasScope).mockReturnValue(true);
    vi.mocked(getWalletBalance).mockResolvedValue({
      balance: 500000,
      withdrawable: 500000,
      held: 0,
      heldForRulings: 0,
      debt: null,
    });
    vi.mocked(listLedgerEntries).mockResolvedValue(ledgerPage([]));
  });

  it("ledger rows show Vietnamese types and statuses", async () => {
    vi.mocked(listLedgerEntries).mockResolvedValue(
      ledgerPage([
        entry("e1", WalletTransactionType.ORDER_SETTLEMENT, 310000),
        entry("e2", WalletTransactionType.COMMISSION, -14000),
        entry("e3", 99 as WalletTransactionType, 1000),
        entry("e4", WalletTransactionType.PLATFORM_VOUCHER_CLAWBACK, -2000),
      ]),
    );
    await renderPage();
    expect(screen.getByText("Thanh toán đơn hàng")).toBeTruthy();
    expect(screen.getByText("Phí hoa hồng")).toBeTruthy();
    expect(screen.getByText("-14.000đ")).toBeTruthy();
    expect(screen.getByText("310.000đ")).toBeTruthy();
    expect(screen.getByText("Không xác định")).toBeTruthy();
    expect(screen.getByText("Thu hồi hỗ trợ mã giảm giá sàn")).toBeTruthy();
    expect(screen.getAllByText("Hoàn tất")).toHaveLength(4);
    expect(document.body.textContent).not.toMatch(/COMPLETED|COMMISSION/);
  });

  it("ledger error keeps the retry state", async () => {
    vi.mocked(listLedgerEntries).mockRejectedValue(new Error("UNAVAILABLE"));
    await renderPage();
    expect(screen.getByText("Không tải được lịch sử giao dịch.")).toBeTruthy();
    expect(screen.getAllByText("Thử lại").length).toBeGreaterThan(0);
    expect(screen.queryByText("Phí hoa hồng")).toBeNull();
    expect(screen.queryByText("Thanh toán đơn hàng")).toBeNull();
    expect(screen.queryByText("Chưa có giao dịch nào")).toBeNull();
    expect(screen.queryByText("Không còn giao dịch nào")).toBeNull();
  });

  it("guest is redirected to login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null as never);
    await expect(
      SellerWalletPage({ searchParams: Promise.resolve({}) }),
    ).rejects.toThrow("NEXT_REDIRECT");
    expect(redirectGuestToLogin).toHaveBeenCalled();
    expect(listLedgerEntries).not.toHaveBeenCalled();
  });

  const ledger = () =>
    screen.getByRole("table", { name: "Lịch sử giao dịch ví" });
  const link = (name: string) => screen.getByRole("link", { name });
  const debtOf = (balance: number) => ({
    balance,
    withdrawable: 0,
    held: 0,
    heldForRulings: 0,
    debt: {
      cause: SellerDebtCause.REFUND,
      orderId: "ord12345-3456",
      since: "3/1/2027",
    },
  });

  it("the ledger goes on with the cursor of the server", async () => {
    vi.mocked(listLedgerEntries).mockResolvedValue(
      ledgerPage(
        [entry("e1", WalletTransactionType.PAYOUT, -1000)],
        "next-cursor",
      ),
    );
    await renderPage();
    expect(listLedgerEntries).toHaveBeenCalledWith("seller-1", "");
    expect(screen.getByText("Lịch sử giao dịch")).toBeInTheDocument();
    expect(link("Trang sau")).toHaveAttribute(
      "href",
      "/seller/wallet?cursor=next-cursor&page=2",
    );
    expect(screen.queryByRole("link", { name: "Trang đầu" })).toBeNull();
  });

  it("the last page of the ledger offers only the way back", async () => {
    vi.mocked(listLedgerEntries).mockResolvedValue(
      ledgerPage([entry("e41", WalletTransactionType.PAYOUT, -1000)]),
    );
    await renderPage({ cursor: "c3", page: "3" });
    expect(listLedgerEntries).toHaveBeenCalledWith("seller-1", "c3");
    expect(link("Trang đầu")).toHaveAttribute("href", "/seller/wallet");
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("keeps both addresses of the ledger and the history", async () => {
    vi.mocked(listLedgerEntries).mockResolvedValue(
      ledgerPage([entry("e21", WalletTransactionType.PAYOUT, -1000)], "c3"),
    );
    vi.mocked(listPayoutHistory).mockResolvedValueOnce(
      Array.from({ length: 21 }, (_, i) => ({
        id: `p${i}`,
        amount: 1000,
        bankCode: "VCB",
        status: "PENDING" as const,
        failure: 0,
        rejectReason: 0,
        createdAt: "1/12/2026",
        paidAt: "",
        transferCode: "",
      })),
    );
    await renderPage({ cursor: "c2", page: "2", payouts: "2" });
    expect(listLedgerEntries).toHaveBeenCalledWith("seller-1", "c2");
    expect(screen.getByText("Trang 2")).toBeInTheDocument();
    expect(link("Trang đầu")).toHaveAttribute(
      "href",
      "/seller/wallet?payouts=2",
    );
    const hrefs = screen
      .getAllByRole("link")
      .map((a) => a.getAttribute("href"));
    expect(hrefs).toContain(
      "/seller/wallet?payouts=2&cursor=c3&back=c2&page=3",
    );
    expect(hrefs).toContain("/seller/wallet?payouts=3&cursor=c2&page=2");
    expect(
      screen
        .getAllByRole("link", { name: "Trang trước" })
        .map((a) => a.getAttribute("href")),
    ).toContain("/seller/wallet?payouts=2");
  });

  it("counts a page without a cursor as the first and says that a page behind one has no more", async () => {
    await renderPage({ page: "4" });
    expect(screen.getByText("Chưa có giao dịch nào")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Trang đầu" })).toBeNull();
    await renderPage({ cursor: "c9", page: "4" });
    expect(screen.getByText("Không còn giao dịch nào")).toBeInTheDocument();
  });

  it("a refused cursor is retried from the first page", async () => {
    vi.mocked(listLedgerEntries).mockRejectedValue(new Error("INVALID"));
    await renderPage({ cursor: "bad", page: "3", payouts: "2" });
    expect(link("Thử lại")).toHaveAttribute("href", "/seller/wallet?payouts=2");
  });

  it("a line links to its order", async () => {
    vi.mocked(listLedgerEntries).mockResolvedValue(
      ledgerPage([
        entry(
          "e1",
          WalletTransactionType.ORDER_SETTLEMENT,
          310000,
          "ord12345-3456",
        ),
        entry("e2", WalletTransactionType.PAYOUT, -1000),
        entry(
          "e3",
          WalletTransactionType.REFUND_DEDUCTION,
          -124000,
          "refund12-3456",
        ),
        entry("e4", WalletTransactionType.ADJUSTMENT, 5000, "adjust12-3456"),
        entry("e5", WalletTransactionType.DEBT_REPAID, 2000),
      ]),
    );
    await renderPage();
    const [, sale, payout, refund, correction, repayment] = within(
      ledger(),
    ).getAllByRole("row");
    for (const [row, orderId] of [
      [sale, "ord12345-3456"],
      [refund, "refund12-3456"],
      [correction, "adjust12-3456"],
    ] as const) {
      expect(
        within(row).getByRole("link", { name: `Đơn #${orderId.slice(0, 8)}` }),
      ).toHaveAttribute("href", `/seller/orders/${orderId}`);
    }
    for (const row of [payout, repayment]) {
      expect(within(row).getByText("–")).toBeInTheDocument();
      expect(within(row).queryByRole("link")).toBeNull();
    }
    expect(await violations(document.body)).toEqual([]);
  });

  it("keeps the debt card after a part was written off", async () => {
    vi.mocked(getWalletBalance).mockResolvedValue(debtOf(-15000));
    vi.mocked(listLedgerEntries).mockResolvedValue(
      ledgerPage([entry("e1", WalletTransactionType.DEBT_WRITTEN_OFF, 5000)]),
    );
    await renderPage();
    const card = screen.getByTestId("wallet-debt");
    expect(card).toHaveTextContent("Đang nợ 15.000đ từ 3/1/2027");
    expect(card).toHaveTextContent("Lý do: khoản hoàn cho người mua.");
    expect(within(ledger()).getByText("Agora xóa nợ")).toBeInTheDocument();
    expect(within(ledger()).getByText("5.000đ")).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
  });

  it.each([0, 5000])("shows no debt card from a balance of 0", async (n) => {
    vi.mocked(getWalletBalance).mockResolvedValue(debtOf(n));
    await renderPage();
    expect(screen.queryByTestId("wallet-debt")).toBeNull();
  });

  it("a failed balance does not read as no debt", async () => {
    vi.mocked(getWalletBalance).mockRejectedValue(new Error("down"));
    vi.mocked(listLedgerEntries).mockResolvedValue(
      ledgerPage([entry("e1", WalletTransactionType.PAYOUT, -1000)]),
    );
    await renderPage();
    expect(screen.getByText("Không tải được số dư ví.")).toBeInTheDocument();
    expect(link("Thử lại")).toHaveAttribute("href", "/seller/wallet");
    expect(screen.queryByTestId("wallet-debt")).toBeNull();
    expect(screen.queryByRole("button", { name: "Rút tiền" })).toBeNull();
    expect(screen.queryByText("Có thể rút")).toBeNull();
    expect(within(ledger()).getByText("Rút tiền")).toBeInTheDocument();
    expect(
      screen.getByRole("table", { name: "Lịch sử rút tiền" }),
    ).toBeInTheDocument();
  });

  it("reads only the wallet of the session", async () => {
    await renderPage({ seller: "seller-2", sellerId: "seller-2" });
    expect(getWalletBalance).toHaveBeenCalledWith("seller-1");
    expect(listLedgerEntries).toHaveBeenCalledWith("seller-1", "");
    expect(listPayoutHistory).toHaveBeenCalledWith("seller-1");
  });
});

it("offers the account of the last payout in the form", async () => {
  vi.mocked(getPrincipal).mockReturnValue({ id: "s1" } as never);
  vi.mocked(hasScope).mockReturnValue(true);
  vi.mocked(getWalletBalance).mockResolvedValue({
    balance: 500000,
    withdrawable: 500000,
    held: 0,
    heldForRulings: 0,
    debt: null,
  });
  vi.mocked(listLedgerEntries).mockResolvedValue({
    entries: [],
    nextCursor: "",
  });
  vi.mocked(getLastPayoutAccount).mockResolvedValue({
    payoutId: "po-9",
    bankCode: "VCB",
    accountNumber: "******6789",
    accountName: "NGUYEN VAN A",
  });
  render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
  fireEvent.click(screen.getByRole("button", { name: "Rút tiền" }));
  expect(getLastPayoutAccount).toHaveBeenCalledWith("s1");
  expect(screen.getByRole("radio", { name: /\*{6}6789/ })).toBeChecked();
});
