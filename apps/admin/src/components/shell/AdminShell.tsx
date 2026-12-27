import type { ReactNode } from "react";

import { menuFor } from "@/domain/areas";
import { logoutAction } from "@/features/auth/actions";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";

export function AdminShell({
  userName,
  scopes,
  children,
}: {
  userName: string;
  scopes: readonly string[];
  children: ReactNode;
}) {
  return (
    <>
      <header className="border-b border-border-subtle bg-surface-card shadow-card">
        <div className="mx-auto flex w-full max-w-page items-center justify-between gap-3 px-4 py-3 md:px-6">
          <div className="flex min-w-0 items-center gap-3">
            <span
              aria-hidden="true"
              className="flex size-9 shrink-0 items-center justify-center rounded-xl bg-action-primary text-sm font-bold text-text-inverse"
            >
              QT
            </span>
            <p className="truncate text-base font-bold text-text-primary md:text-lg">
              Quản trị sàn
            </p>
          </div>
          <div className="flex min-w-0 items-center gap-3">
            {userName ? (
              <span
                className="hidden max-w-48 truncate text-sm text-text-secondary sm:block"
                data-testid="admin-user"
              >
                {userName}
              </span>
            ) : null}
            <form action={logoutAction} className="shrink-0 whitespace-nowrap">
              <Button type="submit" variant="secondary" size="sm">
                Đăng xuất
              </Button>
            </form>
          </div>
        </div>
        <nav aria-label="Quản trị" className="border-t border-border-subtle">
          <div className="mx-auto w-full max-w-page">
            <div className="flex gap-1 overflow-x-auto px-4 py-2 md:px-6">
              {menuFor(scopes).map(({ area, pages }) => (
                <ul key={area} aria-label={area} className="flex gap-1">
                  {pages.map((item) => (
                    <li key={item.path} className="shrink-0 whitespace-nowrap">
                      <Link href={item.path} variant="ghost" size="sm">
                        {item.label}
                      </Link>
                    </li>
                  ))}
                </ul>
              ))}
            </div>
          </div>
        </nav>
      </header>
      <main className="mx-auto w-full max-w-page flex-1 px-4 py-6 md:px-6 md:py-10">
        {children}
      </main>
    </>
  );
}
