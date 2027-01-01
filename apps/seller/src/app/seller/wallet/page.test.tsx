import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { getWalletBalance, listLedgerEntries } from "@/lib/gateway/payment";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import SellerWalletPage from "./page";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace: vi.fn(), refresh: vi.fn() }),
  usePathname: () => "/seller/wallet",
  redirect: vi.fn(),
  notFound: vi.fn(),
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

describe("/seller/wallet money", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(getPrincipal).mockReturnValue({
      id: "seller-1",
      scopes: ["listing.write"],
    } as never);
    vi.mocked(hasScope).mockReturnValue(true);
    vi.mocked(listLedgerEntries).mockResolvedValue({
      entries: [],
      nextCursor: "",
    });
  });

  it("shows what can be paid out and what is held", async () => {
    vi.mocked(getWalletBalance).mockResolvedValue({
      balance: 800000,
      withdrawable: 300000,
      held: 500000,
      debt: null,
    });
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Có thể rút").parentElement).toHaveTextContent(
      "₫300.000",
    );
    expect(screen.getByText("Đang giữ").parentElement).toHaveTextContent(
      "₫500.000",
    );
    expect(
      screen.getByText(
        "Tiền của đơn hàng được giữ đến khi đơn hoàn tất và hết hạn trả hàng.",
      ),
    ).toBeInTheDocument();
    expect(document.body.textContent).not.toContain("₫800.000");
  });

  it("shows the debt of a negative balance", async () => {
    vi.mocked(getWalletBalance).mockResolvedValue({
      balance: -199000,
      withdrawable: 0,
      held: 0,
      debt: null,
    });
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Đang nợ").parentElement).toHaveTextContent(
      "₫199.000",
    );
  });
});
