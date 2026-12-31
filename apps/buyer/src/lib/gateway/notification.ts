/**
 * Server-only gateway module for notification (NotificationService),
 * reached — like every other domain — ONLY through the gateway (ARCHITECTURE
 * Rule 1). A per-request client is built from the caller's httpOnly `session`
 * cookie, mirroring promotion.ts. No business logic lives here: this module
 * just forwards and maps proto → plain view types.
 */
import "server-only";

import { Timestamp } from "@bufbuild/protobuf";
import { createPromiseClient } from "@connectrpc/connect";

import { formatDate } from "@/domain/dateTime";
import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { ParcelReason } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { NotificationService } from "@fe-platform/contract/platform/notification/v1/notification_connect";
import {
  type AlertSubscription,
  AlertType,
  type Notification,
  NotificationCode,
  type NotificationParams,
  type NotificationPrefs,
  NotificationType,
} from "@fe-platform/contract/platform/notification/v1/notification_pb";
import { CancelReason } from "@fe-platform/contract/platform/order/v1/order_pb";

import type { ViewNoticeParams } from "@fe-platform/contract/views/notifications";
import { gatewayTransport } from "@fe-platform/gateway-server";
import { getToken } from "./session.js";

// Build the notification client per request with the caller's bearer, using the
// same single gateway hop as client.ts (kept local so notification stays a
// self-contained gateway module, like promotion.ts).
function notification() {
  const transport = gatewayTransport({ token: getToken() });
  return createPromiseClient(NotificationService, transport);
}

export { AlertType, NotificationType };

export interface ViewNotification {
  id: string;
  title: string;
  body: string;
  type: NotificationType;
  linkUrl: string;
  isRead: boolean;
  createdAt: string;
  code?: string;
  params?: ViewNoticeParams;
}

export interface ViewAlertSubscription {
  id: string;
  listingId: string;
  type: AlertType;
}

function tsToString(seconds?: bigint): string {
  if (!seconds) return "";
  return formatDate(Number(seconds) * 1000);
}

function mapParams(p: NotificationParams): ViewNoticeParams {
  const reason = p.moderationReason;
  const parcel = p.parcelReason;
  const cancel = p.cancelReason;
  const values: ViewNoticeParams = {
    listingId: p.listingId,
    listingTitle: p.listingTitle,
    senderName: p.senderName,
    messageExcerpt: p.messageExcerpt,
    senderErased: p.senderErased,
    amount: p.amount?.toString(),
    previousAmount: p.previousAmount?.toString(),
    xu: p.xu?.toString(),
    stock: p.stock,
    moderationReason:
      reason === undefined
        ? undefined
        : (ModerationReason[reason] ?? "UNKNOWN"),
    trackingCode: p.trackingCode,
    parcelReason:
      parcel === undefined ? undefined : (ParcelReason[parcel] ?? "UNKNOWN"),
    cancelReason:
      cancel === undefined ? undefined : (CancelReason[cancel] ?? "UNKNOWN"),
  };
  return Object.fromEntries(
    Object.entries(values).filter(([, value]) => value !== undefined),
  );
}

function mapNotification(n: Notification): ViewNotification {
  return {
    id: n.id,
    title: n.title,
    body: n.body,
    type: n.type,
    linkUrl: n.linkUrl,
    isRead: n.isRead,
    createdAt: tsToString(n.createdAt?.seconds),
    code: NotificationCode[n.code] ?? "UNKNOWN",
    params: n.params ? mapParams(n.params) : undefined,
  };
}

function mapSubscription(s: AlertSubscription): ViewAlertSubscription {
  return {
    id: s.id,
    listingId: s.listingId,
    type: s.type,
  };
}

export async function listNotifications(
  pageSize = 30,
): Promise<{ notifications: ViewNotification[]; totalUnread: number }> {
  // Errors propagate (empty != failed) so the route's error.tsx can offer a
  // retry instead of rendering an outage as "no notifications yet".
  const res = await notification().listNotifications({ pageSize });
  return {
    notifications: res.notifications.map(mapNotification),
    totalUnread: res.totalUnread,
  };
}

export async function markNotificationRead(id: string): Promise<void> {
  await notification().markAsRead({ id });
}

export async function markAllNotificationsRead(): Promise<void> {
  await notification().markAsRead({ id: "" });
}

// ── Price-drop / back-in-stock alert subscriptions ──────────────────────────

export async function subscribeAlert(
  listingId: string,
  type: AlertType,
): Promise<ViewAlertSubscription | null> {
  const res = await notification().subscribeAlert({ listingId, type });
  return res.subscription ? mapSubscription(res.subscription) : null;
}

export async function unsubscribeAlert(subscriptionId: string): Promise<void> {
  await notification().unsubscribeAlert({ subscriptionId });
}

export async function listAlertSubscriptions(): Promise<
  ViewAlertSubscription[]
> {
  try {
    const res = await notification().listAlertSubscriptions({});
    return res.subscriptions.map(mapSubscription);
  } catch {
    return []; // anonymous / not logged in
  }
}

// ── Notification preferences (per-type toggles) ──────────

export interface ViewNotificationPrefs {
  typeEnabled: Record<string, boolean>;
}

function mapPrefs(p?: NotificationPrefs): ViewNotificationPrefs {
  return {
    typeEnabled: p?.typeEnabled ?? {},
  };
}

export async function getNotificationPrefs(): Promise<ViewNotificationPrefs> {
  try {
    const res = await notification().getNotificationPrefs({});
    return mapPrefs(res.prefs);
  } catch {
    return { typeEnabled: {} };
  }
}

export async function updateNotificationPrefs(
  typeEnabled: Record<string, boolean>,
): Promise<ViewNotificationPrefs> {
  const res = await notification().updateNotificationPrefs({
    prefs: { typeEnabled },
  });
  return mapPrefs(res.prefs);
}
