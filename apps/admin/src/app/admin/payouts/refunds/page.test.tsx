import { render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listProviderRefunds } from "@/lib/gateway/providerRefunds";
import { getPrincipal, getToken } from "@/lib/gateway/session";

import RefundsPage from "./page";

vi.mock("next/navigation", () => ({ redirect: vi.fn(), notFound: vi.fn() }));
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
    scopes: ["admin"],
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

  it("lists nothing without the admin scope or a session", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["listing.write"],
    });
    await open();
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeInTheDocument();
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
