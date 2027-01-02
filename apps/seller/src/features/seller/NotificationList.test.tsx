import { makeClients } from "@/lib/gateway/client";
import { setupUser } from "@/test/user";
import { NotificationAudience } from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { revalidatePath } from "next/cache";
import React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { NotificationList, type NotificationRow } from "./NotificationList";

const push = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({ useRouter: () => ({ push }) }));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/client", () => ({ makeClients: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({ getToken: vi.fn() }));
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() };
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => toast,
}));

const markAsRead = vi.fn();

const row = (over: Partial<NotificationRow> = {}): NotificationRow => ({
  id: "n1",
  title: "Đơn hàng mới",
  body: "Đơn O1.",
  createdAt: "20/12/2026",
  href: "/seller/orders/O1",
  isRead: false,
  ...over,
});

beforeEach(() => {
  vi.clearAllMocks();
  markAsRead.mockResolvedValue({ success: true });
  vi.mocked(makeClients).mockReturnValue({
    notification: { markAsRead },
  } as never);
});

describe("NotificationList", () => {
  it("marks only the notices of the shop", async () => {
    const { container } = render(
      <NotificationList notifications={[row()]} hasUnread />,
    );
    expect(await violations(container)).toEqual([]);
    const user = setupUser();
    const link = screen.getByTestId("notification-item");
    let marked!: (v: unknown) => void;
    markAsRead.mockReturnValue(
      new Promise((r) => {
        marked = r;
      }),
    );
    await user.click(link);
    await user.click(link);
    marked({ success: true });
    await waitFor(() => expect(push).toHaveBeenCalledWith("/seller/orders/O1"));
    expect(markAsRead).toHaveBeenCalledTimes(1);
    expect(markAsRead).toHaveBeenCalledWith({ id: "n1" }, { timeoutMs: 2000 });

    markAsRead.mockClear();
    let done!: (v: unknown) => void;
    markAsRead.mockReturnValue(
      new Promise((r) => {
        done = r;
      }),
    );
    const all = screen.getByRole("button", {
      name: "Đánh dấu tất cả đã đọc",
    });
    await user.click(all);
    await user.click(all);
    done({ success: true });
    await waitFor(() => expect(toast.success).toHaveBeenCalled());
    expect(markAsRead).toHaveBeenCalledTimes(1);
    expect(markAsRead).toHaveBeenCalledWith({
      id: "",
      audience: NotificationAudience.SELLER,
    });
    expect(revalidatePath).toHaveBeenCalledWith("/seller", "layout");
  });

  it("offers no mark when nothing is unread, and a read row makes no call", async () => {
    render(
      <NotificationList
        notifications={[row({ isRead: true })]}
        hasUnread={false}
      />,
    );
    expect(screen.queryByRole("button")).toBeNull();
    expect(screen.queryByText("Chưa đọc")).toBeNull();
    await setupUser().click(screen.getByTestId("notification-item"));
    expect(markAsRead).not.toHaveBeenCalled();
  });

  it("does not open the link when the seller left the page during the mark", async () => {
    let done!: (v: unknown) => void;
    const pending = new Promise((r) => {
      done = r;
    });
    markAsRead.mockReturnValue(pending);
    const view = render(<NotificationList notifications={[row()]} hasUnread />);
    await setupUser().click(screen.getByTestId("notification-item"));
    view.unmount();
    done({ success: true });
    await pending;
    await new Promise((r) => setTimeout(r, 0));
    expect(push).not.toHaveBeenCalled();
  });

  it("a row stays usable after a failed mark", async () => {
    markAsRead.mockRejectedValue(new Error("down"));
    render(<NotificationList notifications={[row({ href: "#" })]} hasUnread />);
    const user = setupUser();
    const link = screen.getByTestId("notification-item");
    await user.click(link);
    await waitFor(() => expect(markAsRead).toHaveBeenCalledTimes(1));
    await new Promise((r) => setTimeout(r, 0));
    await user.click(link);
    await waitFor(() => expect(markAsRead).toHaveBeenCalledTimes(2));
  });

  it("a middle click marks a notice as read, a right click does not", async () => {
    render(<NotificationList notifications={[row()]} hasUnread />);
    const link = screen.getByTestId("notification-item");
    const aux = (button: number) =>
      new MouseEvent("auxclick", { bubbles: true, cancelable: true, button });
    fireEvent(link, aux(2));
    expect(markAsRead).not.toHaveBeenCalled();
    fireEvent(link, aux(1));
    await waitFor(() =>
      expect(markAsRead).toHaveBeenCalledWith(
        { id: "n1" },
        { timeoutMs: 2000 },
      ),
    );
    expect(push).not.toHaveBeenCalled();
  });

  it("shows why a mark of all failed", async () => {
    markAsRead.mockRejectedValue(new Error("down"));
    render(<NotificationList notifications={[row()]} hasUnread />);
    await setupUser().click(
      screen.getByRole("button", { name: "Đánh dấu tất cả đã đọc" }),
    );
    expect((await screen.findByRole("alert")).textContent).not.toBe("");
    expect(toast.error).not.toHaveBeenCalled();
  });
});
