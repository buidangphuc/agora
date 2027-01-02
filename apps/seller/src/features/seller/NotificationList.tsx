"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { BoxLink as Link } from "@fe-platform/ui/adapters/BoxLink";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { focusRing } from "@fe-platform/ui/adapters/focus";
import { unstable_rethrow, useRouter } from "next/navigation";
import React, { type MouseEvent, useEffect, useRef, useState } from "react";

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

const MIDDLE_BUTTON = 1;

function RowLink({ row }: { row: NotificationRow }) {
  const router = useRouter();
  const opening = useRef(false);
  const mounted = useRef(false);

  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  async function markRead() {
    try {
      await markNotificationReadAction(row.id);
    } catch (thrown) {
      unstable_rethrow(thrown);
    }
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
    opening.current = false;
    if (mounted.current && row.href !== "#") router.push(row.href);
  }

  function onAuxClick(e: MouseEvent<HTMLAnchorElement>) {
    if (!row.isRead && e.button === MIDDLE_BUTTON) void markRead();
  }

  return (
    <Link
      href={row.href}
      data-testid="notification-item"
      onClick={onClick}
      onAuxClick={onAuxClick}
      className={`flex items-start gap-3 p-4 transition duration-150 hover:bg-surface-muted ${focusRing} ${
        row.isRead ? "" : "bg-surface-brand"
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
  emptyText = "Chưa có thông báo nào.",
}: {
  notifications: NotificationRow[];
  hasUnread: boolean;
  emptyText?: string;
}) {
  const toast = useToast();
  const { isRunning, run } = useAsyncAction();
  const [error, setError] = useState("");

  function markAll() {
    setError("");
    void run(async () => {
      const res = await markAllNotificationsReadAction();
      if (res.ok) toast.success("Đã đánh dấu tất cả thông báo là đã đọc.");
      else setError(res.error);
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
      {error && <Alert type="error" description={error} />}
      <Card>
        {notifications.length === 0 ? (
          <Empty description={emptyText} />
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
