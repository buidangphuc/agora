import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { NotificationService } from "@fe-platform/contract/platform/notification/v1/notification_connect";
import { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import {
  AlertSubscription,
  ListAlertSubscriptionsResponse,
  ListNotificationsResponse,
  NotificationCode,
  NotificationType,
  type SubscribeAlertRequest,
  SubscribeAlertResponse,
  UnsubscribeAlertResponse,
} from "@fe-platform/contract/platform/notification/v1/notification_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import {
  AlertType,
  listAlertSubscriptions,
  listNotifications,
  subscribeAlert,
  unsubscribeAlert,
} from "./notification.js";

it("alert subscriptions map to and from the contract", async () => {
  const subscribed: SubscribeAlertRequest[] = [];
  const cancelled: string[] = [];
  const stored = new AlertSubscription({
    id: "s1",
    userId: "u1",
    listingId: "L1",
    type: AlertType.PRICE_DROP,
  });
  wire.transport = createRouterTransport(({ service }) => {
    service(NotificationService, {
      subscribeAlert: (req) => {
        subscribed.push(req);
        return new SubscribeAlertResponse({ subscription: stored });
      },
      listAlertSubscriptions: () =>
        new ListAlertSubscriptionsResponse({
          subscriptions: [
            stored,
            { id: "s2", listingId: "L2", type: AlertType.BACK_IN_STOCK },
          ],
        }),
      unsubscribeAlert: (req) => {
        cancelled.push(req.subscriptionId);
        return new UnsubscribeAlertResponse();
      },
    });
  });

  await expect(subscribeAlert("L1", AlertType.PRICE_DROP)).resolves.toEqual({
    id: "s1",
    listingId: "L1",
    type: AlertType.PRICE_DROP,
  });
  expect(subscribed.map((r) => r.toJson())).toEqual([
    { listingId: "L1", type: "ALERT_TYPE_PRICE_DROP" },
  ]);
  await expect(listAlertSubscriptions()).resolves.toEqual([
    { id: "s1", listingId: "L1", type: AlertType.PRICE_DROP },
    { id: "s2", listingId: "L2", type: AlertType.BACK_IN_STOCK },
  ]);
  await unsubscribeAlert("s1");
  expect(cancelled).toEqual(["s1"]);
});

it("notices map to plain codes and parameters", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(NotificationService, {
      listNotifications: () =>
        new ListNotificationsResponse({
          notifications: [
            {
              id: "n1",
              type: NotificationType.SYSTEM,
              code: NotificationCode.LISTING_REJECTED_SELLER,
              params: {
                listingId: "L1",
                listingTitle: "Áo",
                moderationReason: ModerationReason.SCAM,
                amount: 9007199254740993n,
                stock: 0,
              },
            },
            { id: "n2", title: "Đơn mới", body: "Có đơn" },
            { id: "n3", code: 99 as NotificationCode },
          ],
          totalUnread: 3,
        }),
    });
  });

  const { notifications } = await listNotifications();
  expect(notifications[0].code).toBe("LISTING_REJECTED_SELLER");
  expect(notifications[0].params).toStrictEqual({
    listingId: "L1",
    listingTitle: "Áo",
    moderationReason: "SCAM",
    amount: "9007199254740993",
    stock: 0,
  });
  expect(notifications[1]).toMatchObject({
    title: "Đơn mới",
    body: "Có đơn",
    code: "UNSPECIFIED",
    params: undefined,
  });
  expect(notifications[2].code).toBe("UNKNOWN");
});
