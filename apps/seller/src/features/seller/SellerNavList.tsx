"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

import { NOTIFICATIONS_HREF, NavIcon, SELLER_NAV, isNavActive } from "./nav";

/**
 * The seller links. Shared by the desktop sidebar and the mobile Drawer.
 * The active route carries aria-current="page"; when `collapsed` the label is
 * visually hidden but stays the link's accessible name (plus a title tooltip).
 */
export function SellerNavList({
  collapsed = false,
  onNavigate,
  unread = null,
}: {
  collapsed?: boolean;
  onNavigate?: () => void;
  unread?: number | null;
}) {
  const pathname = usePathname() ?? "";
  return (
    <nav aria-label="Kênh người bán">
      <ul className="space-y-1.5">
        {SELLER_NAV.map((item) => {
          const active = isNavActive(item.href, pathname);
          const count = item.href === NOTIFICATIONS_HREF ? (unread ?? 0) : 0;
          return (
            <li key={item.href}>
              <Link
                href={item.href}
                title={collapsed ? item.label : undefined}
                aria-current={active ? "page" : undefined}
                onClick={onNavigate}
                className={`flex min-h-touch items-center gap-3 rounded-xl px-3 text-sm transition duration-150 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring ${
                  collapsed ? "justify-center" : ""
                } ${
                  active
                    ? "bg-primary-50 font-semibold text-action-primary"
                    : "font-medium text-text-secondary hover:bg-surface-muted hover:text-text-primary"
                }`}
              >
                <NavIcon name={item.icon} />
                <span className={collapsed ? "sr-only" : ""}>{item.label}</span>
                {count > 0 && (
                  <>
                    {" "}
                    <span
                      className={`rounded-full bg-action-primary px-1.5 text-xs font-semibold text-white ${
                        collapsed ? "" : "ml-auto"
                      }`}
                    >
                      {count > 99 ? "99+" : count}
                    </span>
                    <span className="sr-only"> chưa đọc</span>
                  </>
                )}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
