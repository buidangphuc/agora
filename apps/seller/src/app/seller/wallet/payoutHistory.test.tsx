import {
  PayoutFailure,
  PayoutRejectReason,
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
  getLastPayoutAccount: vi.fn(async () => null),
  listPayoutHistory: vi.fn(),
}));
vi.mock("@/features/seller/actions", () => ({ requestPayoutAction: vi.fn() }));

const payout = (over = {}) => ({
  id: "p1",
  amount: 100000,
  bankCode: "VCB",
  status: "PENDING" as const,
  failure: PayoutFailure.UNSPECIFIED,
  rejectReason: PayoutRejectReason.UNSPECIFIED,
  createdAt: "1/12/2026",
  paidAt: "",
  transferCode: "",
  ...over,
});

const paid = {
  paidAt: "6/1/2027",
  transferCode: "AGR0TEST0TEST01",
};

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
    debt: null,
  });
  vi.mocked(listLedgerEntries).mockResolvedValue({
    entries: [
      {
        id: "e1",
        sellerId: "seller-1",
        type: WalletTransactionType.ORDER_SETTLEMENT,
        amount: 310000,
        status: WalletEntryStatus.COMPLETED,
        createdAt: "1/11/2026",
        orderId: "",
      },
    ],
    nextCursor: "",
  });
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
        rejectReason: PayoutRejectReason.WRONG_ACCOUNT,
      }),
      payout({ id: "p1", amount: 120000, status: "COMPLETED" }),
    ]);
    await open();
    expect(listPayoutHistory).toHaveBeenCalledWith("seller-1");
    const [, pending, rejected, completed] = within(history()).getAllByRole(
      "row",
    );
    expect(within(pending).getByText("Đang chờ")).toBeInTheDocument();
    expect(within(pending).getByText("100.000đ")).toBeInTheDocument();
    expect(within(pending).getByText("Vietcombank")).toBeInTheDocument();
    expect(within(pending).getByText("1/12/2026")).toBeInTheDocument();
    expect(within(rejected).getByText("Bị từ chối")).toBeInTheDocument();
    expect(
      within(rejected).getByText(
        "Lý do: thông tin tài khoản nhận tiền chưa đúng.",
      ),
    ).toBeInTheDocument();
    expect(
      within(rejected).getByText("Ngân hàng không xác định (XYZ)"),
    ).toBeInTheDocument();
    expect(within(completed).getByText("Đã chuyển tiền")).toBeInTheDocument();
  });

  const rows = () => within(history()).getAllByRole("row").slice(1);

  it("names the day and the code of a transfer only after it was made", async () => {
    vi.mocked(listPayoutHistory).mockResolvedValue([
      payout({ id: "p3" }),
      payout({
        id: "p2",
        status: "PROCESSING",
        transferCode: "AGR0TEST0TEST02",
      }),
      payout({ id: "p1", status: "COMPLETED", ...paid }),
    ]);
    await open();
    const [pending, processing, completed] = rows();
    expect(completed).toHaveTextContent("6/1/2027");
    expect(completed).toHaveTextContent("Mã chuyển khoản: AGR0TEST0TEST01");
    expect(processing).toHaveTextContent("Đang xử lý");
    for (const row of [pending, processing]) {
      expect(within(row).getByText("–")).toBeInTheDocument();
      expect(row).not.toHaveTextContent("Mã chuyển khoản");
    }
    expect(document.body.textContent).not.toContain("AGR0TEST0TEST02");
  });

  it("says why a payout failed", async () => {
    vi.mocked(listPayoutHistory).mockResolvedValue([
      payout({
        id: "p2",
        status: "FAILED",
        failure: PayoutFailure.NAME_MISMATCH,
      }),
      payout({
        id: "p1",
        status: "FAILED",
        failure: PayoutFailure.RETURNED_BY_BANK,
        ...paid,
      }),
    ]);
    await open();
    const [refused, returned] = rows();
    expect(refused).toHaveTextContent("Không thành công");
    expect(refused).toHaveTextContent("Lý do: tên chủ tài khoản không khớp.");
    expect(refused).not.toHaveTextContent("Mã chuyển khoản");
    expect(returned).toHaveTextContent("Không thành công");
    expect(returned).toHaveTextContent(
      "Lý do: ngân hàng trả lại tiền sau khi chuyển.",
    );
    expect(returned).toHaveTextContent("6/1/2027");
    expect(returned).toHaveTextContent("Mã chuyển khoản: AGR0TEST0TEST01");
  });

  it("a failed payout history leaves the balance and the ledger visible", async () => {
    vi.mocked(listPayoutHistory).mockRejectedValue(new Error("UNAVAILABLE"));
    await open();
    expect(
      screen.getByText("Không tải được lịch sử rút tiền."),
    ).toBeInTheDocument();
    expect(screen.getByText("500.000đ")).toBeInTheDocument();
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
    expect(screen.getByText("1.011đ")).toBeInTheDocument();
    expect(screen.getByText("Thanh toán đơn hàng")).toBeInTheDocument();
  });
});

describe("wallet accessibility", () => {
  it("the balance, the ledger and the payouts have no axe violations", async () => {
    vi.mocked(listPayoutHistory).mockResolvedValue([
      payout({
        id: "p1",
        status: "REJECTED",
        rejectReason: PayoutRejectReason.WRONG_ACCOUNT,
      }),
      payout({ id: "p2", status: "COMPLETED", ...paid }),
      payout({ id: "p3", status: "PROCESSING" }),
      payout({
        id: "p4",
        status: "FAILED",
        failure: PayoutFailure.RETURNED_BY_BANK,
        ...paid,
      }),
    ]);
    await open();
    expect(history()).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
  });
});
