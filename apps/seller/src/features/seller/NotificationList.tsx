"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { focusRing } from "@fe-platform/ui/adapters/focus";
import Link from "next/link";
import { useRouter } from "next/navigation";
import React, { type MouseEvent, useRef } from "react";

import {
  markAllNotificationsReadAction,
  markNotificationReadAction,
} from "./notificationActions";

export interface NotificationRow {
  id: string;
  title: string;
  body: string;
  createdAt: string;
  href: string;
  isRead: boolean;
}

function RowLink({ row }: { row: NotificationRow }) {
  const router = useRouter();
  const opening = useRef(false);

  async function markRead() {
    try {
      await markNotificationReadAction(row.id);
    } catch {}
  }

  async function onClick(e: MouseEvent<HTMLAnchorElement>) {
    if (row.isRead) return;
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) {
      void markRead();
      return;
    }
    e.preventDefault();
    if (opening.current) return;
    opening.current = true;
    await markRead();
    if (row.href !== "#") router.push(row.href);
  }

  return (
    <Link
      href={row.href}
      data-testid="notification-item"
      onClick={onClick}
      className={`flex items-start gap-3 p-4 transition duration-150 hover:bg-surface-muted ${focusRing} ${
        row.isRead ? "" : "bg-primary-50"
      }`}
    >
      <div className="min-w-0 flex-1 space-y-1">
        <h2 className="text-sm font-semibold text-text-primary">{row.title}</h2>
        <p className="break-words text-sm text-text-secondary">{row.body}</p>
        <p className="text-xs text-text-secondary">{row.createdAt}</p>
      </div>
      {!row.isRead && (
        <>
          <span
            aria-hidden="true"
            className="mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full bg-action-primary"
          />
          <span className="sr-only">Chưa đọc</span>
        </>
      )}
    </Link>
  );
}

export function NotificationList({
  notifications,
  hasUnread,
}: {
  notifications: NotificationRow[];
  hasUnread: boolean;
}) {
  const toast = useToast();
  const { isRunning, run } = useAsyncAction();

  function markAll() {
    void run(async () => {
      const res = await markAllNotificationsReadAction();
      if (res.ok) toast.success("Đã đánh dấu tất cả thông báo là đã đọc.");
      else toast.error(res.error);
    });
  }

  return (
    <div className="space-y-4">
      {hasUnread && (
        <div className="flex justify-end">
          <Button
            size="sm"
            variant="outline"
            isLoading={isRunning}
            disabled={isRunning}
            onClick={markAll}
          >
            Đánh dấu tất cả đã đọc
          </Button>
        </div>
      )}
      <Card>
        {notifications.length === 0 ? (
          <Empty description="Chưa có thông báo nào." />
        ) : (
          <ul className="divide-y divide-border-subtle">
            {notifications.map((row) => (
              <li key={row.id}>
                <RowLink row={row} />
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}
