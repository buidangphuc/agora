import type { ReactNode } from "react";

import { menuFor } from "@/domain/areas";
import { logoutAction } from "@/features/auth/actions";
import { Button } from "@fe-platform/ui/adapters/Button";
import type { IconName } from "@fe-platform/ui/adapters/Icon";
import { WorkNav } from "@fe-platform/ui/adapters/WorkNav";

const AREA_ICONS: Record<string, IconName> = {
  "Số liệu": "chart",
  "Kiểm duyệt": "flag",
  "Chăm sóc khách hàng": "chat",
  "Đơn hàng": "package",
  "Hoàn và trả": "refresh",
  "Tài chính": "wallet",
  "Xác minh người bán": "shield",
  "Người dùng": "users",
  "Cửa hàng": "store",
  "Hệ thống": "settings",
  "Khuyến mãi": "ticket",
  "Gói và quảng cáo": "megaphone",
  "Chất lượng AI": "star",
};

function Logout({ text }: { text: string }) {
  return (
    <form action={logoutAction} className="whitespace-nowrap">
      <Button type="submit" variant="secondary" size="sm" title="Đăng xuất">
        {text}
      </Button>
    </form>
  );
}

export function AdminShell({
  userName,
  scopes,
  menuFolded = false,
  children,
}: {
  userName: string;
  scopes: readonly string[];
  menuFolded?: boolean;
  children: ReactNode;
}) {
  const groups = menuFor(scopes).map(({ area, pages }) => ({
    name: area,
    items: pages.map((page) => ({
      href: page.path,
      label: page.label,
      icon: AREA_ICONS[area] ?? ("list" as const),
    })),
  }));
  return (
    <div className="min-h-screen md:flex">
      <WorkNav
        label="Quản trị"
        title="Quản trị sàn"
        groups={groups}
        defaultFolded={menuFolded}
        footer={
          <div className="space-y-2">
            {userName ? (
              <p
                className="truncate text-sm text-text-secondary"
                data-testid="admin-user"
              >
                {userName}
              </p>
            ) : null}
            <Logout text="Đăng xuất" />
          </div>
        }
        foldedFooter={<Logout text="Thoát" />}
      />
      <main className="min-w-0 flex-1 px-4 py-6 md:px-6 md:py-10">
        <div className="mx-auto w-full max-w-page">{children}</div>
      </main>
    </div>
  );
}
