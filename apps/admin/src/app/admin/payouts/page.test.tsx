import { render, screen, within } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listPayouts } from "@/lib/gateway/payouts";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import PayoutsPage from "./page";

vi.mock("next/navigation", () => ({ redirect: vi.fn(), notFound: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/payouts", () => ({
  listPayouts: vi.fn(),
  resolvePayout: vi.fn(),
}));

const open = async (sp = {}) =>
  render(await PayoutsPage({ searchParams: Promise.resolve(sp) }));

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({
    id: "a1",
    name: "root",
    scopes: ["payout.view", "payout.decide", "user.view"],
  });
  vi.mocked(getToken).mockReturnValue("tok");
  vi.mocked(listPayouts).mockResolvedValue({
    status: "ok",
    rows: [],
    nextCursor: "",
  });
});

describe("PayoutsPage", () => {
  it("lists the pending payouts by default", async () => {
    await open();
    expect(listPayouts).toHaveBeenCalledTimes(1);
    expect(listPayouts).toHaveBeenCalledWith("PENDING", "");
    expect(
      screen.getByRole("heading", { name: "Yêu cầu rút tiền" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Không có yêu cầu rút tiền nào."),
    ).toBeInTheDocument();
  });

  it("marks a payout with a high income from xu", async () => {
    const row = {
      id: "p1",
      sellerId: "seller-1",
      amount: 500000,
      bankCode: "VCB",
      accountNumber: "0123456789",
      accountName: "Người bán",
      createdAt: "2026-12-25T03:00:00.000Z",
      sellerBalance: 2000000,
      canComplete: true,
      xuIncome: 1500000,
      xuSharePercent: 45.6,
      needsReview: true,
    };
    vi.mocked(listPayouts).mockResolvedValue({
      status: "ok",
      rows: [
        row,
        {
          ...row,
          id: "p2",
          sellerId: "seller-2",
          xuIncome: 20000,
          xuSharePercent: 1,
          needsReview: false,
        },
      ],
      nextCursor: "",
    });
    await open();
    const [, marked, plain] = screen.getAllByRole("row");
    expect(marked).toHaveTextContent("₫1.500.000 (45,6%)");
    expect(
      within(marked as HTMLElement).getByRole("link", { name: "Cần kiểm tra" }),
    ).toHaveAttribute("href", "/admin/users?query=seller-1");
    expect(plain).toHaveTextContent("₫20.000 (1%)");
    expect(plain).not.toHaveTextContent("Cần kiểm tra");
    expect(screen.getAllByRole("button", { name: "Hoàn tất" })).toHaveLength(2);
    for (const button of screen.getAllByRole("button", { name: "Hoàn tất" })) {
      expect(button).toBeEnabled();
    }
  });

  it("marks a row to check without a link for a person without user.view", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "a",
      scopes: ["payout.view"],
    });
    vi.mocked(listPayouts).mockResolvedValue({
      status: "ok",
      rows: [
        {
          id: "p-1",
          sellerId: "seller-1",
          amount: 1000,
          bankCode: "VCB",
          accountName: "A",
          accountNumber: "0123456789",
          status: "PENDING",
          createdAt: "2026-10-05T17:00:00.000Z",
          sellerBalance: 0,
          canComplete: true,
          sellerBanned: false,
          xuIncome: 1500000,
          xuSharePercent: 45.6,
          needsReview: true,
        } as never,
      ],
      nextCursor: "",
    });
    await open();
    expect(screen.getByText("Cần kiểm tra")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Cần kiểm tra" })).toBeNull();
  });

  it("forwards the status and the cursor", async () => {
    await open({ status: "rejected", cursor: "c1" });
    expect(listPayouts).toHaveBeenCalledWith("REJECTED", "c1");
  });

  it("does not list payouts without payout.view", async () => {
    vi.mocked(getPrincipal).mockReturnValue({
      id: "u1",
      name: "b",
      scopes: ["admin"],
    });
    await open();
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listPayouts).not.toHaveBeenCalled();
  });

  it("sends a guest and an expired session to the login", async () => {
    vi.mocked(listPayouts).mockResolvedValue({ status: "unauthenticated" });
    await open();
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fadmin%2Fpayouts",
    );
    vi.mocked(getPrincipal).mockReturnValue(null);
    await open();
    expect(redirect).toHaveBeenCalledTimes(2);
    expect(listPayouts).toHaveBeenCalledTimes(1);
  });

  it("shows the refusal of the gateway", async () => {
    vi.mocked(listPayouts).mockResolvedValue({ status: "forbidden" });
    await open();
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
  });

  it("shows an error instead of an empty list when the list fails", async () => {
    vi.mocked(listPayouts).mockResolvedValue({ status: "unavailable" });
    await open();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách yêu cầu rút tiền. Vui lòng thử lại sau.",
    );
    expect(screen.queryByText("Không có yêu cầu rút tiền nào.")).toBeNull();
  });
});
