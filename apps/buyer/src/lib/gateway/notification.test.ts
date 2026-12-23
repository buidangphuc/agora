import { beforeEach, describe, expect, it, vi } from "vitest";

const rpc = vi.hoisted(() => ({ markAsRead: vi.fn() }));

vi.mock("server-only", () => ({}));
vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: vi.fn(() => ({})),
}));
vi.mock("@connectrpc/connect", async (orig) => ({
  ...(await orig<typeof import("@connectrpc/connect")>()),
  createPromiseClient: vi.fn(() => rpc),
}));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "t") }));

import {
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
    expect(rpc.markAsRead).toHaveBeenCalledWith({ id: "" });
  });

  it("an RPC error throws", async () => {
    rpc.markAsRead.mockRejectedValue(new Error("down"));
    await expect(markNotificationRead("n1")).rejects.toThrow("down");
    await expect(markAllNotificationsRead()).rejects.toThrow("down");
  });
});
