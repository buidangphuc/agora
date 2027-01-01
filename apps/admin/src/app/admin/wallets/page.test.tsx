import { cleanup, render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import type { ReactElement } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal, getToken } from "@/lib/gateway/session";
import {
  type LedgerRow,
  getSellerBalance,
  listSellerLedger,
} from "@/lib/gateway/wallets";
import {
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

import WalletsPage, { metadata } from "./page";

vi.mock("next/navigation", () => ({ redirect: vi.fn(), notFound: vi.fn() }));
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

const open = async (sp: Record<string, string> = {}) => {
  cleanup();
  const el = await WalletsPage({ searchParams: Promise.resolve(sp) });
  render(el as ReactElement);
};

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "m",
    name: "m",
    scopes: ["wallet.view"],
  });
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(getSellerBalance).mockResolvedValue({
    status: "ok",
    balance: -5000,
    withdrawable: 7000,
    held: 3000,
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
    for (const text of ["-₫5.000", "₫7.000", "₫3.000"]) {
      expect(screen.getByText(text)).toBeInTheDocument();
    }
    expect(screen.getAllByRole("row")).toHaveLength(21);
    expect(screen.getAllByText("Thanh toán đơn hàng")).toHaveLength(20);
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/wallets?seller=s-1&cursor=c2",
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
    expect(screen.getByText("₫7.000")).toBeInTheDocument();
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
    expect(screen.queryByText("₫0")).toBeNull();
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
});
