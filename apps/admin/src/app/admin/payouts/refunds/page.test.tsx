import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listProviderRefunds } from "@/lib/gateway/providerRefunds";
import { getPrincipal, getToken } from "@/lib/gateway/session";

import RefundsPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(() => "tok"),
}));
vi.mock("@/lib/gateway/providerRefunds", () => ({
  listProviderRefunds: vi.fn(),
  resolveProviderRefund: vi.fn(),
}));

const open = async (sp = {}) =>
  render(await RefundsPage({ searchParams: Promise.resolve(sp) }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(getPrincipal).mockReturnValue({
    id: "a1",
    name: "root",
    scopes: ["refund.view"],
  });
  vi.mocked(listProviderRefunds).mockResolvedValue({
    status: "ok",
    rows: [],
    nextCursor: "",
  });
});

describe("RefundsPage", () => {
  it("lists the failed refunds by default and forwards the filter", async () => {
    await open();
    expect(listProviderRefunds).toHaveBeenCalledWith("failed", "");
    expect(
      screen.getByText("Không có khoản hoàn tiền nào."),
    ).toBeInTheDocument();
    await open({ filter: "unmatched", cursor: "c1" });
    expect(listProviderRefunds).toHaveBeenLastCalledWith("unmatched", "c1");
  });

  it("lists the transfers of one order", async () => {
    await open({ order: "o-1", filter: "unmatched" });
    expect(listProviderRefunds).toHaveBeenLastCalledWith("all", "", "o-1");
    expect(screen.getByText("Đơn hàng: o-1")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Bỏ lọc đơn hàng" }),
    ).toHaveAttribute("href", "/admin/payouts/refunds?filter=failed");
    expect(
      screen.getByText("Không có khoản hoàn tiền nào."),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { current: true })).toBeNull();
  });

  it("lists nothing without refund.view or a session", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["admin"],
    });
    await open();
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open();
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Fpayouts%2Frefunds",
    );
    expect(listProviderRefunds).not.toHaveBeenCalled();
  });

  it("shows an error instead of an empty list when the list fails", async () => {
    vi.mocked(listProviderRefunds).mockResolvedValue({ status: "unavailable" });
    await open();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách hoàn tiền",
    );
  });
});
