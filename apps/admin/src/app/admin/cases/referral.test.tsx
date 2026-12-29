import { render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listHeldRewards } from "@/lib/gateway/referralRewards";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import CasesPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn((url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  }),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/referralRewards", () => ({
  listHeldRewards: vi.fn(),
  resolveHeldReward: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

const open = async (sp: Record<string, string>) =>
  render(
    await CasesPage({
      searchParams: Promise.resolve({ tab: "referral", ...sp }),
    }),
  );

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getToken).mockReturnValue("t");
  vi.mocked(getPrincipal).mockReturnValue({
    id: "admin-1",
    name: "root",
    scopes: ["admin"],
  });
  vi.mocked(listHeldRewards).mockResolvedValue({
    status: "ok",
    rows: [],
    nextCursor: "",
  });
});

describe("/admin/cases?tab=referral", () => {
  it("opens the waiting rewards by default and marks the tab", async () => {
    await open({});
    expect(listHeldRewards).toHaveBeenCalledWith("HELD", "");
    expect(
      screen.getByRole("link", { name: "Thưởng giới thiệu" }),
    ).toHaveAttribute("aria-current", "page");
  });

  it("passes a known status and cursor and replaces an unknown status", async () => {
    await open({ status: "VOID", cursor: "20" });
    expect(listHeldRewards).toHaveBeenLastCalledWith("VOID", "20");
    await open({ status: "nope" });
    expect(listHeldRewards).toHaveBeenLastCalledWith("HELD", "");
  });

  it("refuses a user without the admin scope", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u",
      name: "b",
      scopes: [],
    });
    await open({});
    expect(screen.getByText("Cần tài khoản Quản trị")).toBeVisible();
    expect(listHeldRewards).not.toHaveBeenCalled();
  });

  it("keeps the tabs when the read fails", async () => {
    vi.mocked(listHeldRewards).mockResolvedValue({ status: "unavailable" });
    await open({});
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách thưởng giới thiệu. Vui lòng thử lại sau.",
    );
    expect(screen.getByRole("link", { name: "Khiếu nại" })).toBeVisible();
  });

  it("sends an expired session to the login page", async () => {
    vi.mocked(listHeldRewards).mockResolvedValue({ status: "unauthenticated" });
    await expect(open({})).rejects.toThrow("NEXT_REDIRECT");
  });
});
