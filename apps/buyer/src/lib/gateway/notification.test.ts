import { beforeEach, describe, expect, it, vi } from "vitest";

const rpc = vi.hoisted(() => ({
  markAsRead: vi.fn(),
  listNotifications: vi.fn(),
}));

vi.mock("server-only", () => ({}));
vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: vi.fn(() => ({})),
}));
vi.mock("@connectrpc/connect", async (orig) => ({
  ...(await orig<typeof import("@connectrpc/connect")>()),
  createPromiseClient: vi.fn(() => rpc),
}));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "t") }));

import { NotificationAudience } from "@fe-platform/contract/platform/notification/v1/notification_pb";

import {
  listNotifications,
  markAllNotificationsRead,
  markNotificationRead,
} from "./notification.js";

beforeEach(() => {
  vi.clearAllMocks();
  rpc.markAsRead.mockResolvedValue({ success: true });
});

describe("mark as read", () => {
  it("one notification sends its id to MarkAsRead", async () => {
    await markNotificationRead("n1");
    expect(rpc.markAsRead).toHaveBeenCalledTimes(1);
    expect(rpc.markAsRead).toHaveBeenCalledWith({ id: "n1" });
  });

  it("all notifications send an empty id to MarkAsRead", async () => {
    await markAllNotificationsRead();
    expect(rpc.markAsRead).toHaveBeenCalledTimes(1);
    expect(rpc.markAsRead).toHaveBeenCalledWith({
      id: "",
      audience: NotificationAudience.BUYER,
    });
  });

  it("the list asks for the notices of a buyer", async () => {
    rpc.listNotifications.mockResolvedValue({
      notifications: [],
      totalUnread: 0,
    });
    await listNotifications(100);
    expect(rpc.listNotifications).toHaveBeenCalledWith({
      pageSize: 100,
      audience: NotificationAudience.BUYER,
    });
  });

  it("an RPC error throws", async () => {
    rpc.markAsRead.mockRejectedValue(new Error("down"));
    await expect(markNotificationRead("n1")).rejects.toThrow("down");
    await expect(markAllNotificationsRead()).rejects.toThrow("down");
  });
});
