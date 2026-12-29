import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listDisputes } from "@/lib/gateway/disputes";
import { listHeldRewards } from "@/lib/gateway/referralRewards";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import CasesPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/disputes", () => ({
  listDisputes: vi.fn(),
  getDispute: vi.fn(),
  resolveDispute: vi.fn(),
}));
vi.mock("@/features/dispute/actions", () => ({
  resolveDisputeAction: vi.fn(),
  createDisputeAction: vi.fn(),
}));
vi.mock("@/lib/gateway/referralRewards", () => ({
  listHeldRewards: vi.fn(async () => ({
    status: "ok",
    rows: [],
    nextCursor: "",
  })),
  resolveHeldReward: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

// Contract: default export `CasesPage({ searchParams: Promise<...> })` (async
// server component, Next 15) with the held referral rewards only.

const admin = { id: "u-admin", name: "Admin", scopes: ["admin"] };
const buyer = { id: "u-buyer", name: "Buyer", scopes: ["order.read"] };
beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(admin);
  vi.mocked(getToken).mockReturnValue("tok");
});

describe("CasesPage", () => {
  it("leads the old flags tab to its own page", async () => {
    render(await CasesPage({ searchParams: Promise.resolve({}) }));
    expect(screen.queryByRole("link", { name: "Hoàn tiền COD" })).toBeNull();
    await CasesPage({ searchParams: Promise.resolve({ tab: "cod" }) });
    expect(redirect).toHaveBeenCalledWith("/admin/cod-flags");
  });

  it("redirects an anonymous visitor keeping the tab (Moderation UI: Anonymous visitor is redirected to login)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(
      await CasesPage({ searchParams: Promise.resolve({ tab: "referral" }) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledWith("/login?returnUrl=%2Fadmin%2Fcases");
    expect(listDisputes).not.toHaveBeenCalled();
  });

  it("renders 403 for a non-admin and calls no RPC (Moderation UI: Non-admin sees the 403 result)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(buyer);
    render(await CasesPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Quay lại trang chủ" }),
    ).toBeTruthy();
    expect(listDisputes).not.toHaveBeenCalled();
  });

  it("opens the held rewards without a tab and draws no tab strip", async () => {
    render(await CasesPage({ searchParams: Promise.resolve({}) }));
    expect(listHeldRewards).toHaveBeenCalledWith("HELD", "");
    expect(
      screen.queryByRole("navigation", { name: "Hồ sơ cần xử lý" }),
    ).toBeNull();
    expect(screen.queryByRole("link", { name: "Khiếu nại" })).toBeNull();
    expect(
      screen.queryByRole("link", { name: "Xác minh người bán" }),
    ).toBeNull();
    expect(listDisputes).not.toHaveBeenCalled();
  });

  it("caps the cursor at 256 characters", async () => {
    render(
      await CasesPage({
        searchParams: Promise.resolve({ cursor: "x".repeat(300) }),
      }),
    );
    expect(listHeldRewards).toHaveBeenCalledWith("HELD", "x".repeat(256));
  });
});
