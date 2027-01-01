import "server-only";

import { NotificationAudience } from "@fe-platform/contract/platform/notification/v1/notification_pb";
import {
  type ViewNotification,
  mapNotification,
} from "@fe-platform/contract/views/notifications";
import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const audience = NotificationAudience.SELLER;
const TIMEOUT_MS = 2000;

function notification() {
  return makeClients(getToken()).notification;
}

export type { ViewNotification };

export async function listNotifications(
  pageNumber: number,
  pageSize: number,
): Promise<{ notifications: ViewNotification[]; totalUnread: number }> {
  const res = await notification().listNotifications({
    pageNumber,
    pageSize,
    audience,
  });
  return {
    notifications: res.notifications.map(mapNotification),
    totalUnread: res.totalUnread,
  };
}

export async function getUnreadCount(): Promise<number | null> {
  try {
    const res = await notification().getUnreadCount(
      { audience },
      { timeoutMs: TIMEOUT_MS },
    );
    return res.unreadCount;
  } catch {
    return null;
  }
}

export async function markNotificationRead(id: string): Promise<void> {
  await notification().markAsRead({ id }, { timeoutMs: TIMEOUT_MS });
}

export async function markAllNotificationsRead(): Promise<void> {
  await notification().markAsRead({ id: "", audience });
}
