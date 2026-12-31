import { sellerAppUrl } from "@/domain/apps";
import { PAGE_SIZE, paginate } from "@/features/account/domain/pagination";
import type {
  ViewNotification,
  ViewNotificationPrefs,
} from "@/lib/gateway/notification";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Tabs } from "@fe-platform/ui/adapters/Tabs";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { focusRing } from "@fe-platform/ui/adapters/focus";
import {
  type AlertSubscriptionRow,
  AlertSubscriptions,
} from "./AlertSubscriptions";
import { MarkAllReadButton } from "./MarkAllReadButton";
import { NotificationPrefsForm } from "./NotificationPrefsForm";
import { NotificationRowLink } from "./NotificationRowLink";
import {
  NOTIFICATION_TABS,
  type NotificationTab,
  groupLabel,
  groupOf,
  typeSlug,
} from "./domain/categories";
import { noticeText } from "./domain/noticeText";

function hrefFor(tab: NotificationTab, page: number): string {
  const params = new URLSearchParams();
  if (tab !== "all") params.set("tab", tab);
  if (page > 1) params.set("page", String(page));
  const query = params.toString();
  return query ? `/notifications?${query}` : "/notifications";
}

function notificationHref(linkUrl: string): string {
  if (!linkUrl) return "#";
  if (/^\/seller(?:[/?#]|$)/.test(linkUrl)) return sellerAppUrl(linkUrl);
  return linkUrl;
}

/**
 * Notification center. Server-rendered: the tab and page come from the URL and
 * the list is filtered here; the row links, "mark all read", the preferences
 * form and the alert subscriptions are client islands. Read state always comes
 * from the server and is never simulated.
 */
export function NotificationsView({
  notifications,
  totalUnread,
  subscriptions,
  prefs,
  tab,
  page,
}: {
  notifications: ViewNotification[];
  totalUnread: number;
  subscriptions: AlertSubscriptionRow[];
  prefs: ViewNotificationPrefs;
  tab: NotificationTab;
  page: number;
}) {
  const countOf = (id: NotificationTab) =>
    id === "all"
      ? notifications.length
      : notifications.filter((n) => groupOf(n.type) === id).length;

  const filtered =
    tab === "all"
      ? notifications
      : notifications.filter((n) => groupOf(n.type) === tab);
  const { rows, page: current } = paginate(filtered, page);

  return (
    <div className="space-y-4">
      <div className="overflow-x-auto">
        <Tabs
          items={NOTIFICATION_TABS.map((t) => ({
            id: t.id,
            label: t.label,
            badge: countOf(t.id),
          }))}
          activeId={tab}
          hrefFor={(id) => hrefFor(id as NotificationTab, 1)}
          variant="pills"
        />
      </div>

      {totalUnread > 0 && <MarkAllReadButton />}

      <Card>
        {rows.length === 0 ? (
          <Empty description="Chưa có thông báo nào trong mục này." />
        ) : (
          <ul className="divide-y divide-border-subtle">
            {rows.map((n) => {
              const text = noticeText(n);
              return (
                <li key={n.id}>
                  <NotificationRowLink
                    id={n.id}
                    href={notificationHref(n.linkUrl)}
                    isRead={n.isRead}
                    type={typeSlug(n.type)}
                    className={`flex items-start gap-3 p-4 transition duration-150 hover:bg-surface-muted ${focusRing} ${
                      n.isRead ? "" : "bg-primary-50"
                    }`}
                  >
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <h3 className="text-sm font-semibold text-text-primary">
                          {text.title}
                        </h3>
                        <Tag>{groupLabel(groupOf(n.type))}</Tag>
                      </div>
                      <p className="text-sm text-text-secondary">{text.body}</p>
                      <p className="text-xs text-text-disabled">
                        {n.createdAt}
                      </p>
                    </div>
                    {!n.isRead && (
                      <>
                        <span
                          aria-hidden="true"
                          className="mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full bg-action-primary"
                        />
                        <span className="sr-only">Chưa đọc</span>
                      </>
                    )}
                  </NotificationRowLink>
                </li>
              );
            })}
          </ul>
        )}
      </Card>

      <Pagination
        current={current}
        total={filtered.length}
        pageSize={PAGE_SIZE}
        hrefFor={(p) => hrefFor(tab, p)}
      />

      <AlertSubscriptions initial={subscriptions} />
      <NotificationPrefsForm initial={prefs} />
    </div>
  );
}
