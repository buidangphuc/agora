import SellerLayout from "@/app/seller/layout";
import { makeClients } from "@/lib/gateway/client";
import { getPrincipal } from "@/lib/gateway/session";
import {
  Notification,
  NotificationAudience,
  NotificationCode,
} from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { render, screen, within } from "@testing-library/react";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import SellerNotificationsPage from "./page";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn() }),
  usePathname: () => "/seller/notifications",
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("next/headers", () => ({
  headers: async () => new Headers(),
  cookies: async () => ({ get: () => undefined }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getToken: vi.fn(),
  getPrincipal: vi.fn(),
  hasSellerAccess: (p: { scopes: string[] }) =>
    p.scopes.includes("listing.write"),
}));
vi.mock("@/lib/gateway/shops", () => ({
  batchGetShops: vi.fn(async () => new Map()),
  shopLabel: () => "Shop",
}));
vi.mock("@/lib/gateway/account", () => ({ getAccountName: vi.fn() }));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));
vi.mock("@/features/seller/onboarding", () => ({
  acceptSellerTerms: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }),
}));

const { BUYER, SELLER } = NotificationAudience;

const notice = (n: number, audience: NotificationAudience) =>
  new Notification({
    id: `${audience}-${n}`,
    audience,
    code: NotificationCode.ORDER_PLACED_SELLER,
    params: { orderId: `O${n}`, amount: 1000n },
    linkUrl: `/seller/orders/O${n}`,
    isRead: n > 2,
  });

const inbox = [
  ...Array.from({ length: 25 }, (_, i) => notice(i + 1, SELLER)),
  ...Array.from({ length: 3 }, (_, i) => notice(i + 100, BUYER)),
];

const of = (audience: NotificationAudience) =>
  inbox.filter((n) => n.audience === audience);

const listNotifications = vi.fn();
const getUnreadCount = vi.fn();
const seller = { id: "s1", name: "S", scopes: ["listing.write"] };

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue(seller);
  listNotifications.mockImplementation(
    async ({ pageSize, pageNumber, audience }) => ({
      notifications: of(audience).slice(
        (pageNumber - 1) * pageSize,
        pageNumber * pageSize,
      ),
      totalUnread: of(audience).filter((n) => !n.isRead).length,
    }),
  );
  getUnreadCount.mockImplementation(async ({ audience }) => ({
    unreadCount: of(audience).filter((n) => !n.isRead).length,
  }));
  vi.mocked(makeClients).mockReturnValue({
    notification: { listNotifications, getUnreadCount },
  } as never);
});

async function open(page?: string) {
  const body = await SellerNotificationsPage({
    searchParams: Promise.resolve(page ? { page } : {}),
  });
  return render(await SellerLayout({ children: body }));
}

const rows = () => screen.queryAllByTestId("notification-item");

describe("seller notifications page", () => {
  it("lists the notices of the shop", async () => {
    const first = await open();
    expect(rows()).toHaveLength(20);
    expect(screen.getAllByText("Chưa đọc")).toHaveLength(2);
    expect(
      screen.getByRole("link", { name: "Thông báo 2 chưa đọc" }),
    ).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Trang trước" })).toBeNull();
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/seller/notifications?page=2",
    );
    expect(await violations(first.container)).toEqual([]);
    first.unmount();

    await open("2");
    expect(rows()).toHaveLength(5);
    expect(screen.queryByRole("link", { name: "Trang sau" })).toBeNull();
    expect(screen.getByRole("link", { name: "Trang trước" })).toHaveAttribute(
      "href",
      "/seller/notifications",
    );
    expect(document.body).not.toHaveTextContent("O100");
  });

  it("offers numbered pages of the notices", async () => {
    await open("2");
    const pager = screen.getByRole("navigation", { name: "Phân trang" });
    expect(
      within(pager).getByRole("link", { name: "Trang 1" }),
    ).toHaveAttribute("href", "/seller/notifications");
  });

  it("opens the order of a notice in the seller app", async () => {
    await open();
    expect(rows()[0]).toHaveAttribute("href", "/seller/orders/O1");
    expect(rows()[0]).toHaveTextContent("Đơn hàng mới");
    expect(rows()[0]).toHaveTextContent("Đơn #O1 trị giá 1.000đ.");
  });

  it("names the wallet in its description", async () => {
    await open();
    expect(
      screen.getByText("Đơn hàng, khoản hoàn, ví và tin nhắn của shop."),
    ).toBeInTheDocument();
  });

  it("says that an inbox is empty", async () => {
    listNotifications.mockResolvedValue({
      notifications: [],
      totalUnread: 0,
    });
    await open();
    expect(screen.getByText("Chưa có thông báo nào.")).toBeInTheDocument();
  });

  it("a later page without notices does not say that the inbox is empty", async () => {
    listNotifications.mockResolvedValue({
      notifications: [],
      totalUnread: 0,
    });
    await open("2");
    expect(screen.getByText("Không còn thông báo nào.")).toBeInTheDocument();
    expect(screen.queryByText("Chưa có thông báo nào.")).toBeNull();
    expect(screen.getByRole("link", { name: "Trang trước" })).toHaveAttribute(
      "href",
      "/seller/notifications",
    );
  });

  it("a failed read is not an empty inbox", async () => {
    listNotifications.mockRejectedValue(new Error("down"));
    getUnreadCount.mockRejectedValue(new Error("down"));
    const failed = await open();
    expect(screen.getByText("Chưa tải được thông báo.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      "/seller/notifications",
    );
    expect(screen.queryByText("Chưa có thông báo nào.")).toBeNull();
    expect(screen.getByRole("link", { name: "Thông báo" })).toBeInTheDocument();
    expect(await violations(failed.container)).toEqual([]);
    failed.unmount();

    vi.mocked(getPrincipal).mockReturnValue({ ...seller, scopes: [] });
    await open();
    expect(
      screen.getByRole("button", { name: "Đồng ý và trở thành Người Bán" }),
    ).toBeInTheDocument();
    expect(screen.queryByText("Chưa tải được thông báo.")).toBeNull();
  });
});
