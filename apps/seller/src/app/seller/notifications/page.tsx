import Link from "next/link";

import { NotificationList } from "@/features/seller/NotificationList";
import { SellerPageHeader } from "@/features/seller/SellerPageHeader";
import { NOTIFICATIONS_HREF } from "@/features/seller/nav";
import { notificationHref } from "@/features/seller/notificationHref";
import { listNotifications } from "@/lib/gateway/notification";
import { noticeText } from "@fe-platform/contract/views/notifications";
import { Alert } from "@fe-platform/ui/adapters/Alert";

export const dynamic = "force-dynamic";

export const metadata = { title: "Thông báo" };

const PAGE_SIZE = 20;

const hrefFor = (page: number) =>
  page > 1 ? `${NOTIFICATIONS_HREF}?page=${page}` : NOTIFICATIONS_HREF;

export default async function SellerNotificationsPage(props: {
  searchParams?: Promise<{ page?: string }>;
}) {
  const asked = Number.parseInt((await props.searchParams)?.page ?? "", 10);
  const page = Number.isFinite(asked) && asked > 0 ? asked : 1;
  let list: Awaited<ReturnType<typeof listNotifications>> | null = null;
  try {
    list = await listNotifications(page, PAGE_SIZE);
  } catch {}

  return (
    <>
      <SellerPageHeader
        title="Thông báo"
        description="Đơn hàng, khoản hoàn, ví và tin nhắn của shop."
        trail={[]}
      />
      {list ? (
        <div className="space-y-4">
          <NotificationList
            hasUnread={list.totalUnread > 0}
            emptyText={page > 1 ? "Không còn thông báo nào." : undefined}
            notifications={list.notifications.map((n) => ({
              ...noticeText(n),
              id: n.id,
              createdAt: n.createdAt,
              href: notificationHref(n.linkUrl),
              isRead: n.isRead,
            }))}
          />
          <nav aria-label="Phân trang" className="flex justify-between gap-3">
            {page > 1 ? (
              <Link href={hrefFor(page - 1)}>Trang trước</Link>
            ) : (
              <span />
            )}
            {list.notifications.length === PAGE_SIZE && (
              <Link href={hrefFor(page + 1)}>Trang sau</Link>
            )}
          </nav>
        </div>
      ) : (
        <Alert
          type="error"
          title="Chưa tải được thông báo."
          action={<a href={hrefFor(page)}>Thử lại</a>}
        />
      )}
    </>
  );
}
