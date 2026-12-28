import {
  WalletEntryStatus,
  WalletTransactionType,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { KycRejectReason } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { render, screen, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listBundlesBySeller } from "@/lib/gateway/listings";
import { getOwnShop } from "@/lib/gateway/shop-owner";
import { getWalletBalance, listLedgerEntries } from "@/lib/gateway/payment";
import {
  getEntitlements,
  getMySubscription,
  listPlans,
} from "@/lib/gateway/promotion";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { getVerificationStatus } from "@/lib/gateway/verification";
import { VerificationStatus } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import SellerPlansPage from "./plans/page";
import SellerShopPage from "./shop/page";
import SellerWalletPage from "./wallet/page";

vi.mock("next/navigation", () => ({
  usePathname: () => "/seller/wallet",
  useRouter: () => ({ replace: vi.fn() }),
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
vi.mock("@/lib/gateway/verification", () => ({
  getVerificationStatus: vi.fn(),
}));
vi.mock("@/lib/gateway/promotion", () => ({
  listPlans: vi.fn(),
  getEntitlements: vi.fn(),
  getMySubscription: vi.fn(),
}));
vi.mock("@/lib/gateway/listings", () => ({
  getListings: vi.fn(async () => new Map()),
  listFeaturedListings: vi.fn(async () => []),
  listBundlesBySeller: vi.fn(),
}));
vi.mock("@/lib/gateway/shop-owner", () => ({ getOwnShop: vi.fn() }));
vi.mock("@/features/seller/actions", () => ({
  requestPayoutAction: vi.fn(),
  subscribeAction: vi.fn(),
  updateShopAction: vi.fn(),
  openShopAction: vi.fn(),
}));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "me",
    name: "Me",
    scopes: ["listing.write"],
  });
  vi.mocked(hasScope).mockReturnValue(true);
});

function status(s: VerificationStatus) {
  vi.mocked(getVerificationStatus).mockResolvedValue({
    status: s,
    badge: s === VerificationStatus.VERIFIED,
    rejectReason: KycRejectReason.UNSPECIFIED,
  });
}

function entries(n: number) {
  return Array.from({ length: n }, (_, i) => ({
    id: `e${i + 1}`,
    type: WalletTransactionType.PAYOUT,
    amount: 1000 + i,
    status: WalletEntryStatus.COMPLETED,
    createdAt: "01/10/2026",
  }));
}

describe("/seller/wallet", () => {
  it("shows the balance and enables payout when positive", async () => {
    vi.mocked(getWalletBalance).mockResolvedValue({
      balance: 750000,
      withdrawable: 750000,
      held: 0,
    });
    vi.mocked(listLedgerEntries).mockResolvedValue(entries(2) as never);
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Có thể rút")).toBeInTheDocument();
    expect(screen.getByText("₫750.000")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Rút tiền" })).toBeEnabled();
  });

  it("disables payout at zero balance", async () => {
    vi.mocked(getWalletBalance).mockResolvedValue({
      balance: 0,
      withdrawable: 0,
      held: 0,
    });
    vi.mocked(listLedgerEntries).mockResolvedValue([]);
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByRole("button", { name: "Rút tiền" })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    expect(screen.getByText("Chưa có giao dịch nào")).toBeInTheDocument();
  });

  it("slices the ledger by ?page= and links neighbours", async () => {
    vi.mocked(getWalletBalance).mockResolvedValue({
      balance: 1,
      withdrawable: 1,
      held: 0,
    });
    vi.mocked(listLedgerEntries).mockResolvedValue(entries(30) as never);
    render(
      await SellerWalletPage({ searchParams: Promise.resolve({ page: "2" }) }),
    );
    const table = screen.getByRole("table", { name: "Lịch sử giao dịch ví" });
    expect(within(table).getAllByRole("row")).toHaveLength(11); // header + 10
    expect(within(table).getByText("₫1.020")).toBeInTheDocument();
    const nav = screen.getByRole("navigation", { name: "Phân trang" });
    expect(
      within(nav).getByRole("link", { name: "Trang trước" }),
    ).toHaveAttribute("href", "/seller/wallet");
  });

  it("an unreadable balance is an Alert with retry, not a fake zero", async () => {
    vi.mocked(getWalletBalance).mockRejectedValue(new Error("down"));
    vi.mocked(listLedgerEntries).mockResolvedValue([]);
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Không tải được số dư ví.")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Rút tiền" })).toBeNull();
  });
});

describe("/seller/wallet verification notice (seller-kyc-ui)", () => {
  const NOTICE = "Cần xác minh danh tính để rút tiền";

  async function open() {
    vi.mocked(getWalletBalance).mockResolvedValue({
      balance: 750000,
      withdrawable: 750000,
      held: 0,
    });
    vi.mocked(listLedgerEntries).mockResolvedValue([]);
    render(await SellerWalletPage({ searchParams: Promise.resolve({}) }));
  }

  it.each([
    ["NOT_SUBMITTED", VerificationStatus.NOT_SUBMITTED],
    ["PENDING", VerificationStatus.PENDING],
    ["REJECTED", VerificationStatus.REJECTED],
  ])("Wallet shows a notice while not verified: %s", async (_n, s) => {
    status(s);
    await open();
    expect(screen.getByText(NOTICE)).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /xác minh/i })).toHaveAttribute(
      "href",
      "/seller/verification",
    );
    expect(getVerificationStatus).toHaveBeenCalledWith("me");
  });

  it("A verified seller sees no notice and can pay out", async () => {
    status(VerificationStatus.VERIFIED);
    await open();
    expect(screen.queryByText(NOTICE)).toBeNull();
    expect(screen.getByRole("button", { name: "Rút tiền" })).toBeEnabled();
  });

  it("Wallet shows a notice while not verified: a status read failure hides the notice and keeps the wallet", async () => {
    vi.mocked(getVerificationStatus).mockRejectedValue(new Error("down"));
    await open();
    expect(screen.queryByText(NOTICE)).toBeNull();
    expect(screen.getByText("₫750.000")).toBeInTheDocument();
  });
});

describe("/seller/plans", () => {
  it("marks the current plan with a Tag and a disabled button", async () => {
    vi.mocked(listPlans).mockResolvedValue([
      {
        id: "p1",
        tier: 1,
        tierText: "Miễn phí",
        price: 0,
        features: ["Cơ bản"],
      },
      {
        id: "p2",
        tier: 2,
        tierText: "Pro",
        price: 199000,
        features: ["Nhiều hơn"],
      },
    ] as never);
    vi.mocked(getEntitlements).mockResolvedValue({
      tier: 1,
      tierText: "Miễn phí",
      maxListings: null,
    } as never);
    vi.mocked(getMySubscription).mockResolvedValue({
      tier: 1,
      tierText: "Miễn phí",
      currentPeriodEnd: "",
      autoRenew: false,
    } as never);
    render(await SellerPlansPage());
    expect(screen.getAllByText("Gói hiện tại").length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "Gói hiện tại" })).toBeDisabled();
    expect(screen.getByRole("button", { name: "Nâng cấp" })).toBeEnabled();
  });
});

describe("/seller/shop", () => {
  it("pre-fills the current display name", async () => {
    vi.mocked(getOwnShop).mockResolvedValue({
      kind: "found",
      shop: {
        shopId: "shop-7",
        ownerId: "me",
        name: "Cửa hàng Hoa Mai",
        province: 1,
        wardCode: "00008",
        tagline: "",
        bannerUrl: "",
        theme: "default",
        version: 1,
      },
    } as never);
    render(await SellerShopPage({}));
    expect(screen.getByLabelText(/Tên gian hàng/)).toHaveValue(
      "Cửa hàng Hoa Mai",
    );
    expect(
      screen.getByRole("link", { name: "Xem gian hàng công khai" }),
    ).toHaveAttribute("href", "http://localhost:3000/shop/shop-7");
  });

  it("starts empty when the seller has no storefront", async () => {
    vi.mocked(getOwnShop).mockResolvedValue({ kind: "none" });
    render(await SellerShopPage({}));
    expect(screen.getByLabelText(/Tên gian hàng/)).toHaveValue("");
    expect(listBundlesBySeller).not.toHaveBeenCalled();
  });
});
