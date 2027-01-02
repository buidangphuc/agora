import { Button } from "@fe-platform/ui/adapters/Button";
import { WorkNav, type WorkNavGroup } from "@fe-platform/ui/adapters/WorkNav";
import type { ReactNode } from "react";

import { logoutAction } from "@/features/auth/actions";
import { BRAND } from "@/features/parcels/domain/words";

const GROUPS: WorkNavGroup[] = [
  {
    items: [
      { href: "/overview", label: "Tổng quan", icon: "chart" },
      { href: "/parcels", label: "Kiện hàng", icon: "package" },
      { href: "/incidents", label: "Sự cố", icon: "warning" },
    ],
  },
];

function Logout({ short = false }: { short?: boolean }) {
  return (
    <form action={logoutAction}>
      <Button
        type="submit"
        variant="secondary"
        size="sm"
        aria-label={short ? "Đăng xuất" : undefined}
      >
        {short ? "Thoát" : "Đăng xuất"}
      </Button>
    </form>
  );
}

export function Shell({
  userName,
  defaultFolded = false,
  children,
}: {
  userName: string;
  defaultFolded?: boolean;
  children: ReactNode;
}) {
  return (
    <div className="flex min-h-screen flex-col md:flex-row">
      <WorkNav
        label={BRAND}
        title={BRAND}
        groups={GROUPS}
        defaultFolded={defaultFolded}
        footer={
          <div className="space-y-2">
            <p className="truncate text-sm text-text-secondary">{userName}</p>
            <Logout />
          </div>
        }
        foldedFooter={<Logout short />}
      />
      <main className="min-w-0 flex-1 px-4 py-6 md:px-6 md:py-10">
        <div className="mx-auto w-full max-w-page">{children}</div>
      </main>
    </div>
  );
}
