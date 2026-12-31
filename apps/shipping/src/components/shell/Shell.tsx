import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import type { ReactNode } from "react";

import { logoutAction } from "@/features/auth/actions";
import { BRAND } from "@/features/parcels/domain/words";

const PAGES = [
  { path: "/overview", label: "Tổng quan" },
  { path: "/parcels", label: "Kiện hàng" },
  { path: "/incidents", label: "Sự cố" },
];

export function Shell({
  userName,
  children,
}: {
  userName: string;
  children: ReactNode;
}) {
  return (
    <>
      <header className="border-b border-border-subtle bg-surface-card shadow-card">
        <div className="mx-auto flex w-full max-w-page items-center justify-between gap-3 px-4 py-3 md:px-6">
          <p className="truncate text-base font-bold text-text-primary md:text-lg">
            {BRAND}
          </p>
          <div className="flex min-w-0 items-center gap-3">
            <span className="hidden max-w-48 truncate text-sm text-text-secondary sm:block">
              {userName}
            </span>
            <form action={logoutAction} className="shrink-0 whitespace-nowrap">
              <Button type="submit" variant="secondary" size="sm">
                Đăng xuất
              </Button>
            </form>
          </div>
        </div>
        <nav aria-label={BRAND} className="border-t border-border-subtle">
          <ul className="mx-auto flex w-full max-w-page gap-1 overflow-x-auto px-4 py-2 md:px-6">
            {PAGES.map((page) => (
              <li key={page.path} className="shrink-0 whitespace-nowrap">
                <Link href={page.path} variant="ghost" size="sm">
                  {page.label}
                </Link>
              </li>
            ))}
          </ul>
        </nav>
      </header>
      <main className="mx-auto w-full max-w-page flex-1 px-4 py-6 md:px-6 md:py-10">
        {children}
      </main>
    </>
  );
}
