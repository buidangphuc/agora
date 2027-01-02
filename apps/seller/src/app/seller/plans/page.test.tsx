import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { subscribeAction } from "@/features/seller/actions";
import {
  type PlanTier,
  getEntitlements,
  getMySubscription,
  listPlans,
} from "@/lib/gateway/promotion";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import SellerPlansPage from "./page";

const toastSuccess = vi.hoisted(() => vi.fn());

vi.mock("next/navigation", () => ({
  usePathname: () => "/seller/plans",
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("guest-redirect");
  }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  hasScope: vi.fn(),
}));
vi.mock("@/lib/gateway/promotion", async () => {
  const actual = await vi
    .importActual<object>("@/lib/gateway/promotion")
    .catch(() => ({}));
  return {
    ...actual,
    PlanTier: { UNSPECIFIED: 0, FREE: 1, PRO: 2, PREMIUM: 3 },
    listPlans: vi.fn(),
    getEntitlements: vi.fn(),
    getMySubscription: vi.fn(),
  };
});
vi.mock("@/features/seller/actions", () => ({
  subscribeAction: vi.fn(),
  cancelSubscriptionAction: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: toastSuccess, error: vi.fn(), warning: vi.fn() }),
}));

const PLANS = [
  {
    id: "p-free",
    tier: 1,
    price: 0,
    features: [],
    termDays: 30,
  },
  {
    id: "p-pro",
    tier: 2,
    price: 199000,
    features: [],
    termDays: 30,
  },
  {
    id: "p-prem",
    tier: 3,
    price: 499000,
    features: [],
    termDays: 30,
  },
];
const PERIOD_END = "2026-12-12T18:30:00.000Z";

function sub(tier: number, autoRenew: boolean) {
  return {
    planId: ["", "p-free", "p-pro", "p-prem"][tier],
    tier,
    active: true,
    currentPeriodEnd: tier === 1 ? "" : PERIOD_END,
    autoRenew,
  };
}

function cardOf(name: string): HTMLElement {
  let el: HTMLElement | null = screen.getByRole("heading", { name });
  while (el && !el.querySelector("button")) el = el.parentElement;
  if (!el) throw new Error(`no card for ${name}`);
  return el;
}

function tagOf(card: HTMLElement) {
  return within(card)
    .getAllByText("Gói hiện tại")
    .find((e) => e.tagName !== "BUTTON" && !e.closest("button"));
}

async function renderPage() {
  render(await SellerPlansPage());
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "me",
    name: "Me",
    scopes: ["listing.write"],
  });
  vi.mocked(hasScope).mockReturnValue(true);
  vi.mocked(listPlans).mockResolvedValue(PLANS as never);
  vi.mocked(getMySubscription).mockResolvedValue(sub(1, false));
  vi.mocked(getEntitlements).mockResolvedValue({
    tier: 1 as PlanTier,
    maxListings: { unlimited: false, count: 10 },
  });
});

describe("SellerPlansPage", () => {
  it("renders prices per term in whole VND", async () => {
    await renderPage();
    const pro = cardOf("Pro").textContent ?? "";
    const prem = cardOf("Premium").textContent ?? "";
    expect(pro).toMatch(/199\.000đ\s*\/\s*30 ngày/);
    expect(prem).toMatch(/499\.000đ\s*\/\s*30 ngày/);
    expect(document.body.textContent).not.toMatch(
      /(?:[5-9]\d\d|\d{4,})\.\d{3}đ/,
    );
  });

  it("lists the benefits of each plan on its own card", async () => {
    vi.mocked(listPlans).mockResolvedValue(
      PLANS.map((p) => ({ ...p, features: [`Quyền lợi ${p.id}`] })) as never,
    );
    await renderPage();
    const items = screen.getAllByRole("listitem");
    expect(items.map((i) => i.textContent).slice(-3)).toEqual([
      "✓Quyền lợi p-free",
      "✓Quyền lợi p-pro",
      "✓Quyền lợi p-prem",
    ]);
  });

  it("a scheduled downgrade is announced against the current plan", async () => {
    vi.mocked(getMySubscription).mockResolvedValue(sub(2, true));
    vi.mocked(subscribeAction).mockResolvedValue({
      ok: true,
      data: { ...sub(2, true), tier: "PRO" },
    });
    await renderPage();
    fireEvent.click(
      within(cardOf("Miễn phí")).getByRole("button", { name: "Hạ gói" }),
    );
    fireEvent.click(screen.getByRole("button", { name: "Xác nhận đăng ký" }));
    await waitFor(() =>
      expect(toastSuccess).toHaveBeenCalledWith(
        "Sẽ chuyển sang gói đã chọn từ 13/12/2026",
      ),
    );
  });

  it.each([
    [{ unlimited: false, count: 10 }, "Số tin tối đa: 10"],
    [{ unlimited: false, count: 0 }, "Số tin tối đa: 0"],
    [{ unlimited: true, count: 0 }, "Số tin tối đa: Không giới hạn"],
  ])("shows the allowance %o as %s", async (maxListings, text) => {
    vi.mocked(getEntitlements).mockResolvedValue({
      tier: 1 as PlanTier,
      maxListings,
    });
    await renderPage();
    expect(screen.getByText(text)).toBeInTheDocument();
  });

  it("shows no allowance when it could not be read", async () => {
    vi.mocked(getEntitlements).mockResolvedValue({
      tier: 1 as PlanTier,
      maxListings: null,
    });
    await renderPage();
    expect(screen.queryByText(/Số tin tối đa/)).toBeNull();
  });

  it("shows period end and renewal for the current paid plan", async () => {
    vi.mocked(getMySubscription).mockResolvedValue(sub(2, true));
    vi.mocked(getEntitlements).mockResolvedValue({
      tier: 2 as PlanTier,
      maxListings: { unlimited: false, count: 100 },
    });
    await renderPage();
    const pro = cardOf("Pro");
    expect(tagOf(pro)).toBeTruthy();
    expect(
      within(pro).getByRole("button", { name: "Gói hiện tại" }),
    ).toHaveAttribute("aria-disabled", "true");
    expect(
      within(pro).getByText("Hết hạn ngày 13/12/2026"),
    ).toBeInTheDocument();
    expect(within(pro).getByText("Tự động gia hạn: Bật")).toBeInTheDocument();
    expect(
      within(pro).getByRole("button", { name: "Hủy gia hạn" }),
    ).toBeInTheDocument();
    expect(within(cardOf("Premium")).queryByText(/Hết hạn ngày/)).toBeNull();
  });

  it("treats a missing subscription as FREE", async () => {
    await renderPage();
    const free = cardOf("Miễn phí");
    expect(tagOf(free)).toBeTruthy();
    expect(free.textContent).toContain("10");
    expect(screen.queryByText(/Hết hạn ngày/)).toBeNull();
    expect(screen.queryByRole("button", { name: "Hủy gia hạn" })).toBeNull();
  });

  it("shows no cancel button for a paid plan with auto renew off", async () => {
    vi.mocked(getMySubscription).mockResolvedValue(sub(2, false));
    await renderPage();
    expect(screen.queryByRole("button", { name: "Hủy gia hạn" })).toBeNull();
    expect(
      within(cardOf("Pro")).getByText("Tự động gia hạn: Tắt"),
    ).toBeInTheDocument();
    expect(
      within(cardOf("Pro")).getByText("Sẽ chuyển về Miễn phí ngày 13/12/2026"),
    ).toBeInTheDocument();
  });

  it("fails closed when the subscription cannot be read", async () => {
    vi.mocked(getMySubscription).mockRejectedValue(new Error("unavailable"));
    await renderPage();
    expect(
      screen.getByText("Không tải được gói hiện tại. Thử lại sau."),
    ).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Pro" })).toBeInTheDocument();
    expect(screen.queryAllByText("Gói hiện tại")).toHaveLength(0);
    const buttons = screen.getAllByRole("button");
    expect(buttons.length).toBeGreaterThanOrEqual(3);
    for (const b of buttons) expect(b).toHaveAttribute("aria-disabled", "true");
  });

  it("renders nothing without the listing scope and issues no reads", async () => {
    vi.mocked(hasScope).mockReturnValue(false);
    expect(await SellerPlansPage()).toBeNull();
    expect(listPlans).not.toHaveBeenCalled();
    expect(getMySubscription).not.toHaveBeenCalled();
    expect(getEntitlements).not.toHaveBeenCalled();
  });
});
