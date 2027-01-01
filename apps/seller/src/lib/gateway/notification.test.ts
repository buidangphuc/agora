import { NotificationAudience } from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client.js";
import { getUnreadCount, markNotificationRead } from "./notification.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

const rpc = vi.fn();

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    notification: { getUnreadCount: rpc, markAsRead: rpc },
  } as never);
});

describe("getUnreadCount", () => {
  it("does not hold the layout for a service that hangs", async () => {
    rpc.mockResolvedValue({ unreadCount: 3 });
    await expect(getUnreadCount()).resolves.toBe(3);
    expect(rpc).toHaveBeenCalledWith(
      { audience: NotificationAudience.SELLER },
      { timeoutMs: 2000 },
    );
  });
});

describe("markNotificationRead", () => {
  it("does not hold the link for a service that hangs", async () => {
    rpc.mockResolvedValue({});
    await markNotificationRead("n1");
    expect(rpc).toHaveBeenCalledWith({ id: "n1" }, { timeoutMs: 2000 });
  });
});
