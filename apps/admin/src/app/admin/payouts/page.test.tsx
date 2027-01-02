import { PayoutFailure } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { cleanup, render, screen, within } from "@testing-library/react";
import { redirect } from "next/navigation";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { payoutRow } from "@/features/admin/testing/payoutRow";
import { listPayouts } from "@/lib/gateway/payouts";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import PayoutsPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/payouts", () => ({
  listPayouts: vi.fn(),
  resolvePayout: vi.fn(),
  findPayout: vi.fn(),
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

afterEach(cleanup);

describe("PayoutsPage", () => {
  it("lists the pending payouts by default", async () => {
    await open();
    expect(listPayouts).toHaveBeenCalledTimes(1);
    expect(listPayouts).toHaveBeenCalledWith({ status: "PENDING" }, "");
    expect(
      screen.getByRole("heading", { name: "Yêu cầu rút tiền" }),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Không có yêu cầu rút tiền nào."),
    ).toBeInTheDocument();
  });

  it("marks a payout with a high income from xu", async () => {
    const row = payoutRow({
      amount: 500000,
      sellerBalance: 2000000,
      xuIncome: 1500000,
      xuSharePercent: 45.6,
      needsReview: true,
    });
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
    expect(marked).toHaveTextContent("1.500.000đ (45,6%)");
    expect(
      within(marked as HTMLElement).getByRole("link", { name: "Cần kiểm tra" }),
    ).toHaveAttribute("href", "/admin/users?query=seller-1");
    expect(plain).toHaveTextContent("20.000đ (1%)");
    expect(plain).not.toHaveTextContent("Cần kiểm tra");
    expect(screen.getAllByRole("button", { name: "Duyệt" })).toHaveLength(2);
    for (const button of screen.getAllByRole("button", { name: "Duyệt" })) {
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
        payoutRow({
          xuIncome: 1500000,
          xuSharePercent: 45.6,
          needsReview: true,
        }),
      ],
      nextCursor: "",
    });
    await open();
    expect(screen.getByText("Cần kiểm tra")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Cần kiểm tra" })).toBeNull();
  });

  it("forwards the status and the cursor", async () => {
    await open({ status: "rejected", cursor: "c1" });
    expect(listPayouts).toHaveBeenCalledWith({ status: "REJECTED" }, "c1");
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

  it("lists the payouts to transfer with their age", async () => {
    vi.mocked(listPayouts).mockResolvedValue({
      status: "ok",
      rows: [
        payoutRow({
          status: "PROCESSING",
          approvedAt: new Date(Date.now() - 2 * 3_600_000).toISOString(),
        }),
      ],
      nextCursor: "",
    });
    await open({ status: "processing" });
    expect(listPayouts).toHaveBeenCalledWith({ status: "PROCESSING" }, "");
    expect(screen.getByText(/\(2 giờ\)/)).toBeInTheDocument();
    await open({ status: "nope" });
    expect(listPayouts).toHaveBeenLastCalledWith({ status: "PENDING" }, "");
  });

  it("lists the money without an owner", async () => {
    vi.mocked(listPayouts).mockResolvedValue({
      status: "ok",
      rows: [
        payoutRow({
          status: "FAILED",
          unclaimed: true,
          accountErased: true,
          accountName: "",
          accountNumber: "",
          transferCode: "AGR0TEST0TEST01",
          failure: PayoutFailure.RETURNED_BY_BANK,
        }),
      ],
      nextCursor: "",
    });
    await open({ status: "unclaimed" });
    expect(vi.mocked(listPayouts).mock.calls).toEqual([
      [{ unclaimed: true }, ""],
    ]);
    const [, row] = screen.getAllByRole("row");
    expect(row).toHaveTextContent("Đã xóa");
    expect(row).toHaveTextContent("AGR0TEST0TEST01");
    expect(row).toHaveTextContent("ngân hàng trả lại tiền sau khi chuyển");
    expect(within(row as HTMLElement).queryByRole("button")).toBeNull();
  });

  it("tells a failed list of unclaimed money from an empty one", async () => {
    vi.mocked(listPayouts).mockResolvedValue({ status: "unavailable" });
    await open({ status: "unclaimed" });
    expect(screen.getByRole("alert")).toHaveTextContent("Không tải được");
    expect(
      screen.queryByText("Không có khoản tiền nào không có chủ."),
    ).toBeNull();
    cleanup();
    vi.mocked(listPayouts).mockResolvedValue({
      status: "ok",
      rows: [],
      nextCursor: "",
    });
    await open({ status: "unclaimed" });
    expect(
      screen.getByText("Không có khoản tiền nào không có chủ."),
    ).toBeInTheDocument();
  });
});
