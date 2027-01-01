import {
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  getWalletBalance,
  listLedgerEntries,
  listPayoutHistory,
} from "@/lib/gateway/payment";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import SellerWalletPage from "./page";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/seller/wallet",
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  hasScope: vi.fn(),
}));
vi.mock("@/lib/gateway/payment", () => ({
  getWalletBalance: vi.fn(),
  listLedgerEntries: vi.fn(),
  listPayoutHistory: vi.fn(),
}));
vi.mock("@/features/seller/actions", () => ({ requestPayoutAction: vi.fn() }));

const payout = (over = {}) => ({
  id: "p1",
  amount: 100000,
  bankCode: "VCB",
  status: "PENDING" as const,
  reason: "",
  createdAt: "1/12/2026",
  ...over,
});

const open = async (sp = {}) =>
  render(await SellerWalletPage({ searchParams: Promise.resolve(sp) }));
const history = () => screen.getByRole("table", { name: "Lịch sử rút tiền" });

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
  vi.mocked(listLedgerEntries).mockResolvedValue([
    {
      id: "e1",
      sellerId: "seller-1",
      type: WalletTransactionType.ORDER_SETTLEMENT,
      amount: 310000,
      status: WalletEntryStatus.COMPLETED,
      createdAt: "1/11/2026",
    },
  ]);
  vi.mocked(listPayoutHistory).mockResolvedValue([]);
});

describe("Payout history", () => {
  it("lists the payouts with their status and reject reason", async () => {
    vi.mocked(listPayoutHistory).mockResolvedValue([
      payout({ id: "p3" }),
      payout({
        id: "p2",
        amount: 150000,
        bankCode: "XYZ",
        status: "REJECTED",
        reason: "Sai số tài khoản",
      }),
      payout({ id: "p1", amount: 120000, status: "COMPLETED" }),
    ]);
    await open();
    expect(listPayoutHistory).toHaveBeenCalledWith("seller-1");
    const [, pending, rejected, completed] = within(history()).getAllByRole(
      "row",
    );
    expect(within(pending).getByText("Đang chờ")).toBeInTheDocument();
    expect(within(pending).getByText("₫100.000")).toBeInTheDocument();
    expect(within(pending).getByText("Vietcombank")).toBeInTheDocument();
    expect(within(pending).getByText("1/12/2026")).toBeInTheDocument();
    expect(within(rejected).getByText("Bị từ chối")).toBeInTheDocument();
    expect(within(rejected).getByText("Sai số tài khoản")).toBeInTheDocument();
    expect(
      within(rejected).getByText("Ngân hàng không xác định (XYZ)"),
    ).toBeInTheDocument();
    expect(within(completed).getByText("Đã chuyển tiền")).toBeInTheDocument();
  });

  it("a failed payout history leaves the balance and the ledger visible", async () => {
    vi.mocked(listPayoutHistory).mockRejectedValue(new Error("UNAVAILABLE"));
    await open();
    expect(
      screen.getByText("Không tải được lịch sử rút tiền."),
    ).toBeInTheDocument();
    expect(screen.getByText("₫500.000")).toBeInTheDocument();
    expect(screen.getByText("Thanh toán đơn hàng")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Rút tiền" })).toBeEnabled();
  });

  it("says when there is no payout", async () => {
    await open();
    expect(
      within(history()).getByText("Chưa có yêu cầu rút tiền nào"),
    ).toBeInTheDocument();
  });

  it("pages the history apart from the ledger", async () => {
    vi.mocked(listPayoutHistory).mockResolvedValue(
      Array.from({ length: 12 }, (_, i) =>
        payout({ id: `p${i}`, amount: 1000 + i }),
      ),
    );
    await open({ page: "1", payouts: "2" });
    expect(within(history()).getAllByRole("row")).toHaveLength(3);
    expect(screen.getByText("₫1.011")).toBeInTheDocument();
    expect(screen.getByText("Thanh toán đơn hàng")).toBeInTheDocument();
  });
});

describe("wallet accessibility", () => {
  it("the balance, the ledger and a rejected payout have no axe violations", async () => {
    vi.mocked(listPayoutHistory).mockResolvedValue([
      payout({ status: "REJECTED", reason: "Sai số tài khoản" }),
    ]);
    await open();
    expect(history()).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
  });
});
