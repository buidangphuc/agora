import { UserStatusReason } from "@fe-platform/contract/platform/identity/v1/identity_pb";
import { cleanup, render, screen } from "@testing-library/react";
import { redirect } from "next/navigation";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { listDisputesOfUser } from "@/lib/gateway/disputes";
import { listStaffOrders } from "@/lib/gateway/orders";
import { getPrincipal, getToken } from "@/lib/gateway/session";
import { listUsers } from "@/lib/gateway/users";
import CustomerPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: vi.fn(),
}));
vi.mock("@/lib/gateway/users", () => ({ listUsers: vi.fn() }));
vi.mock("@/lib/gateway/orders", () => ({ listStaffOrders: vi.fn() }));
vi.mock("@/lib/gateway/disputes", () => ({ listDisputesOfUser: vi.fn() }));

const member = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "s-1", name: "s", scopes });

const open = async (userId = "u-1") =>
  render(await CustomerPage({ params: Promise.resolve({ userId }) }));

const account = (id: string, displayName: string) => ({
  id,
  displayName,
  loginHint: "a***@example.com",
  roles: ["buyer"],
  status: "active" as const,
  statusReason: UserStatusReason.UNSPECIFIED,
  statusUntil: "",
});

const heading = (name: string) => screen.queryByRole("heading", { name });

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getToken).mockReturnValue("t");
  member("user.view", "order.view", "dispute.view");
  vi.mocked(listUsers).mockResolvedValue({
    status: "ok",
    users: [account("u-9", "u-1 giả"), account("u-1", "Người Mua")],
    nextCursor: "",
  });
  vi.mocked(listStaffOrders).mockResolvedValue({
    status: "ok",
    rows: [
      {
        id: "o-1",
        buyerId: "u-1",
        sellerId: "u-2",
        status: 1,
        totalAmount: 1000,
        paymentMethod: 1,
        itemCount: 1,
        createdAt: "2026-12-01T00:00:00.000Z",
        paidAt: "",
      },
    ],
    nextCursor: "",
  });
  vi.mocked(listDisputesOfUser).mockResolvedValue({
    status: "ok",
    disputes: [
      {
        id: "d-1",
        orderId: "o-1",
        claimantId: "u-1",
        defendantId: "u-2",
        reason: "Hàng lỗi",
        resolution: "",
        returnId: "",
        evidenceUrls: [],
        status: "OPEN",
        ruling: "",
        awardedValue: 0,
        awardLimit: 0,
        awardFixed: false,
        createdAt: "2026-12-02T00:00:00.000Z",
      },
    ],
    nextCursor: "",
  });
});

afterEach(cleanup);

describe("/admin/customers/[userId]", () => {
  it("reads each part only with its permission", async () => {
    const parts = [
      ["user.view", "Tài khoản", listUsers],
      ["order.view", "Đơn đã mua", listStaffOrders],
      ["dispute.view", "Khiếu nại liên quan", listDisputesOfUser],
    ] as const;
    for (let mask = 1; mask < 8; mask++) {
      const has = parts.map((_, i) => (mask & (1 << i)) !== 0);
      vi.mocked(listUsers).mockClear();
      vi.mocked(listStaffOrders).mockClear();
      vi.mocked(listDisputesOfUser).mockClear();
      member(...parts.filter((_, i) => has[i]).map(([p]) => p));
      await open();
      parts.forEach(([, title, rpc], i) => {
        expect(heading(title) !== null).toBe(has[i]);
        expect(rpc).toHaveBeenCalledTimes(has[i] ? 1 : 0);
      });
      cleanup();
    }
  });

  it("shows the person, their orders and their disputes", async () => {
    await open();
    expect(listUsers).toHaveBeenCalledWith({ query: "u-1" }, "");
    expect(listStaffOrders).toHaveBeenCalledWith({ buyerId: "u-1" }, "");
    expect(listDisputesOfUser).toHaveBeenCalledWith("u-1");
    expect(heading("Khách hàng Người Mua")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "o-1" })).toHaveAttribute(
      "href",
      "/admin/orders/o-1",
    );
    expect(screen.getByRole("link", { name: "Hàng lỗi" })).toHaveAttribute(
      "href",
      "/admin/disputes?dispute=d-1",
    );
    expect(screen.getByText("Người khiếu nại")).toBeInTheDocument();
  });

  it("names the reason of the account status", async () => {
    vi.mocked(listUsers).mockResolvedValue({
      status: "ok",
      users: [
        { ...account("u-1", "Người Mua"), statusReason: UserStatusReason.SCAM },
      ],
      nextCursor: "",
    });
    await open();
    expect(screen.getByText("Lừa đảo")).toBeInTheDocument();
    expect(screen.queryByText("scam")).toBeNull();
  });

  it("says when the account is not found", async () => {
    vi.mocked(listUsers).mockResolvedValue({
      status: "ok",
      users: [account("u-9", "u-1 giả")],
      nextCursor: "",
    });
    await open();
    expect(screen.getByText("Không tìm thấy tài khoản này.")).toBeVisible();
    expect(screen.queryByText("u-1 giả")).toBeNull();
  });

  it("keeps the other parts when one fails", async () => {
    vi.mocked(listStaffOrders).mockResolvedValue({ status: "unavailable" });
    await open();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được phần này. Vui lòng thử lại sau.",
    );
    expect(heading("Khách hàng Người Mua")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Hàng lỗi" })).toBeVisible();
  });

  it("calls nothing without a permission", async () => {
    member("admin");
    await open();
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    vi.mocked(getPrincipal).mockReturnValue(null);
    await CustomerPage({ params: Promise.resolve({ userId: "u-1" }) });
    expect(vi.mocked(redirect).mock.calls[0]?.[0]).toBe(
      "/login?returnUrl=%2Fadmin%2Fcustomers%2Fu-1",
    );
    expect(listUsers).not.toHaveBeenCalled();
    expect(listStaffOrders).not.toHaveBeenCalled();
    expect(listDisputesOfUser).not.toHaveBeenCalled();
  });
});
