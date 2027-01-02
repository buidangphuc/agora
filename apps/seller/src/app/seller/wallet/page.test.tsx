import { violations } from "@fe-platform/ui/testing/axe";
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
  getLastPayoutAccount: vi.fn(async () => null),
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
      heldForRulings: 0,
      debt: null,
    });
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Có thể rút").parentElement).toHaveTextContent(
      "300.000đ",
    );
    expect(screen.getByText("Đang giữ").parentElement).toHaveTextContent(
      "500.000đ",
    );
    expect(
      screen.getByText(
        "Tiền của đơn hàng được giữ đến khi đơn hoàn tất, hết hạn trả hàng và không còn khiếu nại.",
      ),
    ).toBeInTheDocument();
    expect(document.body.textContent).not.toContain("800.000");
  });

  it("names the part that waits for a ruled cash", async () => {
    const line = "Trong đó 75.290đ chờ bạn trả tiền mặt theo phán quyết.";
    const wallet = {
      balance: 800000,
      withdrawable: 300000,
      held: 500000,
      debt: null,
    };
    vi.mocked(getWalletBalance).mockResolvedValue({
      ...wallet,
      heldForRulings: 75290,
    });
    const ruled = render(
      await SellerWalletPage({ searchParams: Promise.resolve({}) }),
    );
    expect(screen.getByText("Đang giữ").parentElement).toHaveTextContent(
      "500.000đ",
    );
    expect(screen.getByText(line)).toBeInTheDocument();
    expect(await violations(ruled.container)).toEqual([]);
    ruled.unmount();

    vi.mocked(getWalletBalance).mockResolvedValue({
      ...wallet,
      heldForRulings: 0,
    });
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Đang giữ").parentElement).toHaveTextContent(
      "500.000đ",
    );
    expect(document.body.textContent).not.toContain("phán quyết");
  });

  it("shows the debt of a negative balance", async () => {
    vi.mocked(getWalletBalance).mockResolvedValue({
      balance: -199000,
      withdrawable: 0,
      held: 0,
      heldForRulings: 0,
      debt: null,
    });
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Đang nợ").parentElement).toHaveTextContent(
      "199.000đ",
    );
  });
});
