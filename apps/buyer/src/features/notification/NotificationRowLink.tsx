"use client";

import { BoxLink as Link } from "@fe-platform/ui/adapters/BoxLink";
import { unstable_rethrow, useRouter } from "next/navigation";
import { type MouseEvent, type ReactNode, useEffect, useRef } from "react";

import { markNotificationReadAction } from "./actions";

const MIDDLE_BUTTON = 1;

export function NotificationRowLink({
  id,
  href,
  isRead,
  type,
  className,
  children,
}: {
  id: string;
  href: string;
  isRead: boolean;
  type: string;
  className: string;
  children: ReactNode;
}) {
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
      await markNotificationReadAction(id);
    } catch (thrown) {
      unstable_rethrow(thrown);
    }
  }

  async function onClick(e: MouseEvent<HTMLAnchorElement>) {
    if (isRead) return;
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) {
      void markRead();
      return;
    }
    e.preventDefault();
    if (opening.current) return;
    opening.current = true;
    await markRead();
    opening.current = false;
    if (mounted.current && href !== "#") router.push(href);
  }

  function onAuxClick(e: MouseEvent<HTMLAnchorElement>) {
    if (!isRead && e.button === MIDDLE_BUTTON) void markRead();
  }

  return (
    <Link
      href={href}
      data-testid="notification-item"
      data-type={type}
      className={className}
      onClick={onClick}
      onAuxClick={onAuxClick}
    >
      {children}
    </Link>
  );
}
