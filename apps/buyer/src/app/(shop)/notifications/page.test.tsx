import {
  markAllNotificationsReadAction,
  markNotificationReadAction,
  removeAlertSubscriptionAction,
  updateNotificationPrefsAction,
} from "@/features/notification/actions";
import { getListing, getListings } from "@/lib/gateway/listings";
import {
  type ViewNotification,
  getNotificationPrefs,
  listAlertSubscriptions,
  listNotifications,
} from "@/lib/gateway/notification";
import { getPrincipal } from "@/lib/gateway/session";
import { setupUser } from "@/test/user";
import {
  AlertType,
  NotificationAudience,
  NotificationType,
} from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { act, render, screen, within } from "@testing-library/react";
import { redirect } from "next/navigation";
import { beforeEach, describe, expect, it, vi } from "vitest";
import NotificationsPage from "./page";

const toast = vi.hoisted(() => ({
  success: vi.fn(),
  error: vi.fn(),
  info: vi.fn(),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));
const push = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ push }),
  redirect: vi.fn((url: string) => {
    throw new Error(`NEXT_REDIRECT:${url}`);
  }),
  notFound: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({ getPrincipal: vi.fn() }));
vi.mock("@/lib/gateway/listings", () => ({
  getListing: vi.fn(),
  getListings: vi.fn(),
}));
vi.mock("@/lib/gateway/notification", () => ({
  listNotifications: vi.fn(),
  listAlertSubscriptions: vi.fn(),
  getNotificationPrefs: vi.fn(),
}));
vi.mock("@/features/notification/actions", () => ({
  markAllNotificationsReadAction: vi.fn(),
  markNotificationReadAction: vi.fn(),
  removeAlertSubscriptionAction: vi.fn(),
  updateNotificationPrefsAction: vi.fn(),
}));

function note(
  i: number,
  type: NotificationType,
  isRead = true,
): ViewNotification {
  return {
    id: `n${i}`,
    title: `Thông báo ${i}`,
    body: `Nội dung ${i}`,
    type,
    audience: NotificationAudience.BUYER,
    linkUrl: `/x/${i}`,
    isRead,
    createdAt: "04/10/2026",
  };
}

const NOTES: ViewNotification[] = [
  note(1, NotificationType.ORDER, false),
  note(2, NotificationType.CHAT),
  note(3, NotificationType.PRICE_DROP),
  note(4, NotificationType.ORDER),
];

const MARK_ALL = "Đánh dấu tất cả đã đọc";

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(getPrincipal).mockReturnValue({ id: "u", name: "t", scopes: [] });
  vi.mocked(listNotifications).mockResolvedValue({
    notifications: NOTES,
    totalUnread: 1,
  });
  vi.mocked(listAlertSubscriptions).mockResolvedValue([
    { id: "sub1", listingId: "l1", type: AlertType.PRICE_DROP },
  ]);
  vi.mocked(getListings).mockResolvedValue(
    new Map([["l1", { title: "Áo thun" }]]) as never,
  );
  vi.mocked(getNotificationPrefs).mockResolvedValue({
    typeEnabled: {
      NOTIFICATION_TYPE_ORDER: true,
      NOTIFICATION_TYPE_CHAT: false,
    },
  });
});

describe("/notifications", () => {
  it("redirects an anonymous visitor to /login with returnUrl", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(NotificationsPage({})).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith("/login?returnUrl=%2Fnotifications");
  });

  it("[Query string of the guarded page is preserved] notifications keeps its query in returnUrl", async () => {
    vi.mocked(getPrincipal).mockReturnValue(null);
    await expect(
      NotificationsPage({ searchParams: Promise.resolve({ tab: "alerts" }) }),
    ).rejects.toThrow("NEXT_REDIRECT");
    expect(redirect).toHaveBeenCalledWith(
      "/login?returnUrl=%2Fnotifications%3Ftab%3Dalerts",
    );
  });

  it("keeps data-testid and data-type on notification and alert rows", async () => {
    render(await NotificationsPage({}));
    const items = screen.getAllByTestId("notification-item");
    expect(items).toHaveLength(4);
    expect(items[0]).toHaveAttribute("data-type", "order");
    expect(items[2]).toHaveAttribute("data-type", "price_drop");
    const alert = screen.getByTestId("alert-subscription");
    expect(alert).toHaveAttribute("data-type", "price_drop");
    expect(within(alert).getByRole("button", { name: "Hủy" })).toBeVisible();
  });

  it("reads the titles of all alert subscriptions with one batch call", async () => {
    vi.mocked(listAlertSubscriptions).mockResolvedValue([
      { id: "sub1", listingId: "l1", type: AlertType.PRICE_DROP },
      { id: "sub2", listingId: "gone", type: AlertType.PRICE_DROP },
    ]);
    render(await NotificationsPage({}));
    expect(getListings).toHaveBeenCalledTimes(1);
    expect(getListings).toHaveBeenCalledWith(["l1", "gone"]);
    expect(getListing).not.toHaveBeenCalled();
    const rows = screen.getAllByTestId("alert-subscription");
    expect(rows[0]).toHaveTextContent("Áo thun");
    expect(rows[1]).toHaveTextContent("Sản phẩm gone");
  });

  it("writes the words of a coded notice", async () => {
    vi.mocked(listNotifications).mockResolvedValue({
      notifications: [
        {
          ...note(1, NotificationType.CHAT),
          title: "",
          body: "",
          code: "CHAT_MESSAGE_RECIPIENT",
          params: { senderName: "Shop An", messageExcerpt: "Còn hàng không?" },
        },
        {
          ...note(2, NotificationType.SYSTEM),
          title: "",
          body: "",
          code: "LISTING_APPROVED_SELLER",
          params: { listingTitle: "Áo thun" },
        },
      ],
      totalUnread: 0,
    });
    render(await NotificationsPage({}));
    const items = screen.getAllByTestId("notification-item");
    expect(items[0]).toHaveTextContent("Tin nhắn mới từ Shop An");
    expect(items[0]).toHaveTextContent("Còn hàng không?");
    expect(items[1]).toHaveTextContent("Sản phẩm đã được duyệt");
    expect(items[1]).toHaveTextContent(
      'Sản phẩm "Áo thun" đã được duyệt và đang bán.',
    );
  });

  it("selects the tab from ?tab= and lists only that group", async () => {
    render(
      await NotificationsPage({
        searchParams: Promise.resolve({ tab: "order" }),
      }),
    );
    const tabs = screen.getByRole("navigation", { name: "Tabs" });
    expect(
      within(tabs).getByRole("link", { name: /Đơn hàng/ }),
    ).toHaveAttribute("aria-current", "page");
    expect(
      within(tabs).getByRole("link", { name: /Đơn hàng/ }),
    ).toHaveAttribute("href", "/notifications?tab=order");
    expect(screen.getAllByTestId("notification-item")).toHaveLength(2);
    expect(screen.queryByText("Thông báo 2")).toBeNull();
  });

  it("an unknown tab falls back to all", async () => {
    render(
      await NotificationsPage({
        searchParams: Promise.resolve({ tab: "bogus" }),
      }),
    );
    expect(screen.getAllByTestId("notification-item")).toHaveLength(4);
    expect(
      within(screen.getByRole("navigation", { name: "Tabs" })).getByRole(
        "link",
        {
          name: /Tất cả/,
        },
      ),
    ).toHaveAttribute("aria-current", "page");
  });

  it("shows tab counts and marks unread rows with a hidden label", async () => {
    render(await NotificationsPage({}));
    const tabs = screen.getByRole("navigation", { name: "Tabs" });
    expect(
      within(tabs).getByRole("link", { name: /Tất cả/ }),
    ).toHaveTextContent("4");
    expect(screen.getAllByText("Chưa đọc")).toHaveLength(1);
  });

  it("renders the link of a notice unchanged", async () => {
    vi.mocked(listNotifications).mockResolvedValue({
      notifications: [
        { ...note(1, NotificationType.ORDER), linkUrl: "/sellers/x" },
        { ...note(2, NotificationType.ORDER), linkUrl: "/checkout/pay/o2" },
        { ...note(3, NotificationType.ORDER), linkUrl: "/seller/orders/o1" },
        { ...note(4, NotificationType.ORDER), linkUrl: "" },
      ],
      totalUnread: 0,
    });
    render(await NotificationsPage({}));
    expect(
      screen
        .getAllByTestId("notification-item")
        .map((item) => item.getAttribute("href")),
    ).toEqual(["/sellers/x", "/checkout/pay/o2", "/seller/orders/o1", "#"]);
  });

  it("notices about money stand with the orders", async () => {
    vi.mocked(listNotifications).mockResolvedValue({
      notifications: [note(1, NotificationType.MONEY, false)],
      totalUnread: 1,
    });
    vi.mocked(markAllNotificationsReadAction).mockResolvedValue({ ok: true });
    render(
      await NotificationsPage({
        searchParams: Promise.resolve({ tab: "order" }),
      }),
    );
    const item = screen.getByTestId("notification-item");
    expect(item).toHaveAttribute("data-type", "money");
    expect(item).toHaveTextContent("Đơn hàng");
    expect(
      screen.getByText("Thông báo về tiền, hoàn và trả luôn được gửi."),
    ).toBeInTheDocument();
    const group = screen.getByRole("group", { name: "Loại thông báo" });
    expect(within(group).getAllByRole("checkbox")).toHaveLength(2);
    await setupUser().click(screen.getByRole("button", { name: MARK_ALL }));
    expect(markAllNotificationsReadAction).toHaveBeenCalledTimes(1);
  });

  it("clicking an unread row marks that notification as read and opens it", async () => {
    vi.mocked(markNotificationReadAction).mockResolvedValue({ ok: true });
    render(await NotificationsPage({}));
    await setupUser().click(screen.getAllByTestId("notification-item")[0]);
    expect(markNotificationReadAction).toHaveBeenCalledTimes(1);
    expect(markNotificationReadAction).toHaveBeenCalledWith("n1");
    await vi.waitFor(() => expect(push).toHaveBeenCalledWith("/x/1"));
  });

  it("offers mark all as read while anything is unread, also outside the loaded rows", async () => {
    vi.mocked(listNotifications).mockResolvedValue({
      notifications: NOTES.map((n) => ({ ...n, isRead: true })),
      totalUnread: 3,
    });
    render(await NotificationsPage({}));
    expect(screen.queryByText("Chưa đọc")).toBeNull();
    expect(screen.getByRole("button", { name: MARK_ALL })).toBeEnabled();
  });

  it("hides mark all as read when nothing is unread", async () => {
    vi.mocked(listNotifications).mockResolvedValue({
      notifications: NOTES.map((n) => ({ ...n, isRead: true })),
      totalUnread: 0,
    });
    render(await NotificationsPage({}));
    expect(screen.queryByRole("button", { name: MARK_ALL })).toBeNull();
  });

  it("mark all as read is pending while it runs, then toasts success", async () => {
    let resolve!: (v: { ok: true }) => void;
    const pending = new Promise<{ ok: true }>((r) => {
      resolve = r;
    });
    vi.mocked(markAllNotificationsReadAction).mockReturnValue(pending);
    const user = setupUser();
    render(await NotificationsPage({}));
    const button = screen.getByRole("button", { name: MARK_ALL });
    await user.click(button);
    await user.click(button);
    expect(button).toHaveAttribute("aria-busy", "true");
    expect(button).toBeDisabled();
    expect(markAllNotificationsReadAction).toHaveBeenCalledTimes(1);
    expect(toast.success).not.toHaveBeenCalled();

    await act(async () => {
      resolve({ ok: true });
      await pending;
    });
    expect(toast.success).toHaveBeenCalledWith(
      "Đã đánh dấu tất cả thông báo là đã đọc.",
    );
  });

  it("a failed mark all as read toasts the error and keeps the unread rows", async () => {
    vi.mocked(markAllNotificationsReadAction).mockResolvedValue({
      ok: false,
      error: "Lỗi.",
    });
    render(await NotificationsPage({}));
    const button = screen.getByRole("button", { name: MARK_ALL });
    await setupUser().click(button);
    expect(toast.error).toHaveBeenCalledWith("Lỗi.");
    expect(toast.success).not.toHaveBeenCalled();
    expect(screen.getAllByText("Chưa đọc")).toHaveLength(1);
    expect(button).toBeEnabled();
  });

  it("an empty tab shows Empty inside the list area", async () => {
    render(
      await NotificationsPage({
        searchParams: Promise.resolve({ tab: "system" }),
      }),
    );
    expect(
      screen.getByText("Chưa có thông báo nào trong mục này."),
    ).toBeInTheDocument();
    expect(screen.queryAllByTestId("notification-item")).toHaveLength(0);
  });

  it("paginates 20 per page via ?page=", async () => {
    vi.mocked(listNotifications).mockResolvedValue({
      notifications: Array.from({ length: 45 }, (_, i) =>
        note(i, NotificationType.ORDER),
      ),
      totalUnread: 0,
    });
    render(
      await NotificationsPage({ searchParams: Promise.resolve({ page: "3" }) }),
    );
    expect(screen.getAllByTestId("notification-item")).toHaveLength(5);
    const nav = screen.getByRole("navigation", { name: "Phân trang" });
    expect(within(nav).getByRole("link", { name: "Trang 2" })).toHaveAttribute(
      "href",
      "/notifications?page=2",
    );
  });
});

describe("alert subscriptions and preferences", () => {
  it("cancelling a subscription removes the row and toasts", async () => {
    const user = setupUser();
    vi.mocked(removeAlertSubscriptionAction).mockResolvedValue({ ok: true });
    render(await NotificationsPage({}));
    await user.click(screen.getByRole("button", { name: "Hủy" }));
    expect(removeAlertSubscriptionAction).toHaveBeenCalledWith("sub1", "l1");
    expect(screen.queryByTestId("alert-subscription")).toBeNull();
    expect(toast.info).toHaveBeenCalledWith("Đã hủy theo dõi thông báo.");
  });

  it("saving preferences is pending then toasts success", async () => {
    const user = setupUser();
    vi.mocked(updateNotificationPrefsAction).mockResolvedValue({ ok: true });
    render(await NotificationsPage({}));
    await user.click(screen.getByLabelText("Tin nhắn từ shop"));
    await user.click(screen.getByRole("button", { name: "Lưu tùy chọn" }));
    expect(updateNotificationPrefsAction).toHaveBeenCalledWith({
      NOTIFICATION_TYPE_ORDER: true,
      NOTIFICATION_TYPE_CHAT: true,
    });
    expect(toast.success).toHaveBeenCalledWith("Đã lưu tùy chọn thông báo.");
  });

  it("offers no digest frequency", async () => {
    render(await NotificationsPage({}));
    const save = screen.getByRole("button", { name: "Lưu tùy chọn" });
    const form = save.closest("form") as HTMLFormElement;
    expect(within(form).queryByRole("combobox")).toBeNull();
    expect(screen.queryByText(/tổng hợp/i)).toBeNull();
  });

  it("offers only the notification types a preference can turn off", async () => {
    render(await NotificationsPage({}));
    const group = screen.getByRole("group", { name: "Loại thông báo" });
    const boxes = within(group).getAllByRole("checkbox");
    expect(boxes).toHaveLength(2);
    expect(boxes[0]).toHaveAccessibleName("Cập nhật đơn hàng");
    expect(boxes[1]).toHaveAccessibleName("Tin nhắn từ shop");
  });

  it("the save button is busy and disabled until the preferences action resolves", async () => {
    const user = setupUser();
    let resolve!: (v: { ok: true }) => void;
    const pending = new Promise<{ ok: true }>((r) => {
      resolve = r;
    });
    vi.mocked(updateNotificationPrefsAction).mockReturnValue(pending);
    render(await NotificationsPage({}));
    const save = screen.getByRole("button", { name: "Lưu tùy chọn" });
    await user.click(save);
    expect(save).toHaveAttribute("aria-busy", "true");
    expect(save).toBeDisabled();
    expect(toast.success).not.toHaveBeenCalled();

    await act(async () => {
      resolve({ ok: true });
      await pending;
    });
    expect(toast.success).toHaveBeenCalledWith("Đã lưu tùy chọn thông báo.");
    expect(save).toBeEnabled();
  });

  it("a failed save toasts the error and keeps the unsaved toggles", async () => {
    const user = setupUser();
    vi.mocked(updateNotificationPrefsAction).mockResolvedValue({
      ok: false,
      error: "Lưu thất bại.",
    });
    render(await NotificationsPage({}));
    const chat = screen.getByLabelText("Tin nhắn từ shop");
    expect(chat).not.toBeChecked();
    await user.click(chat);
    await user.click(screen.getByRole("button", { name: "Lưu tùy chọn" }));
    expect(toast.error).toHaveBeenCalledWith("Lưu thất bại.");
    expect(chat).toBeChecked();
  });
});

describe("/notifications accessibility", () => {
  it("the list, the alerts and the preferences have no axe violations", async () => {
    render(await NotificationsPage({}));
    expect(await violations(document.body)).toEqual([]);
  });
});
