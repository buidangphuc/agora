import {
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getWalletBalance, listLedgerEntries } from "@/lib/gateway/payment";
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
  listPayoutHistory: vi.fn(async () => []),
}));
vi.mock("@/features/seller/actions", () => ({
  requestPayoutAction: vi.fn(),
}));

function entry(id: string, type: WalletTransactionType, amount: number) {
  return {
    id,
    sellerId: "seller-1",
    type,
    amount,
    status: WalletEntryStatus.COMPLETED,
    createdAt: "01/11/2026",
  };
}

async function renderPage() {
  const ui = await SellerWalletPage({ searchParams: Promise.resolve({}) });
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
    });
  });

  it("ledger rows show Vietnamese types and statuses", async () => {
    vi.mocked(listLedgerEntries).mockResolvedValue([
      entry("e1", WalletTransactionType.ORDER_SETTLEMENT, 310000),
      entry("e2", WalletTransactionType.COMMISSION, -14000),
      entry("e3", 99 as WalletTransactionType, 1000),
      entry("e4", WalletTransactionType.PLATFORM_VOUCHER_CLAWBACK, -2000),
    ] as never);
    await renderPage();
    expect(screen.getByText("Thanh toán đơn hàng")).toBeTruthy();
    expect(screen.getByText("Phí hoa hồng")).toBeTruthy();
    expect(screen.getByText("-₫14.000")).toBeTruthy();
    expect(screen.getByText("₫310.000")).toBeTruthy();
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
  });

  it("guest is redirected to login", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null as never);
    await expect(
      SellerWalletPage({ searchParams: Promise.resolve({}) }),
    ).rejects.toThrow("NEXT_REDIRECT");
    expect(redirectGuestToLogin).toHaveBeenCalled();
    expect(listLedgerEntries).not.toHaveBeenCalled();
  });
});
