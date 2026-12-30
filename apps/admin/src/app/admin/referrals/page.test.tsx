import { cleanup, render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listDisputes } from "@/lib/gateway/disputes";
import { listHeldRewards } from "@/lib/gateway/referralRewards";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import ReferralsPage from "./page";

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

const viewer = { id: "u-view", name: "Viewer", scopes: ["referral.view"] };
const decider = {
  id: "u-both",
  name: "Both",
  scopes: ["referral.view", "referral.decide"],
};
const buyer = { id: "u-buyer", name: "Buyer", scopes: ["order.read"] };
const held = {
  id: "r-1",
  referrerId: "u-inviter",
  refereeId: "u-invited",
  orderId: "o-1",
  sellerId: "u-shop",
  orderTotal: 9000,
  amountXu: 10000,
  signals: ["SMALL_ORDER" as const],
  createdAt: "2026-10-05T00:00:00Z",
  note: "",
  resolvedBy: "",
  resolvedAt: "",
  resolution: "",
};
beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(viewer);
  vi.mocked(getToken).mockReturnValue("tok");
});

describe("ReferralsPage", () => {
  it("shows each part by its permission", async () => {
    vi.mocked(listHeldRewards).mockResolvedValue({
      status: "ok",
      rows: [held as never],
      nextCursor: "",
    });
    render(await ReferralsPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("u-shop")).toBeInTheDocument();
    expect(screen.queryByRole("button")).toBeNull();
    cleanup();

    vi.mocked(getPrincipal).mockReturnValue(decider);
    render(await ReferralsPage({ searchParams: Promise.resolve({}) }));
    expect(
      screen.getByRole("button", { name: "Trả thưởng" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Hủy thưởng" }),
    ).toBeInTheDocument();
    cleanup();

    vi.clearAllMocks();
    vi.mocked(getToken).mockReturnValue("tok");
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u",
      name: "n",
      scopes: ["admin"],
    });
    render(await ReferralsPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listHeldRewards).not.toHaveBeenCalled();
  });

  it("redirects an anonymous visitor keeping the tab (Moderation UI: Anonymous visitor is redirected to login)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    vi.mocked(getToken).mockReturnValue(undefined);
    expect(
      await ReferralsPage({ searchParams: Promise.resolve({}) }),
    ).toBeNull();
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Freferrals",
    );
    expect(listDisputes).not.toHaveBeenCalled();
  });

  it("renders 403 for a non-admin and calls no RPC (Moderation UI: Non-admin sees the 403 result)", async () => {
    vi.mocked(getPrincipal).mockReturnValue(buyer);
    render(await ReferralsPage({ searchParams: Promise.resolve({}) }));
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Quay lại trang chủ" }),
    ).toBeTruthy();
    expect(listDisputes).not.toHaveBeenCalled();
  });

  it("opens the held rewards without a tab and draws no tab strip", async () => {
    render(await ReferralsPage({ searchParams: Promise.resolve({}) }));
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
      await ReferralsPage({
        searchParams: Promise.resolve({ cursor: "x".repeat(300) }),
      }),
    );
    expect(listHeldRewards).toHaveBeenCalledWith("HELD", "x".repeat(256));
  });
});
