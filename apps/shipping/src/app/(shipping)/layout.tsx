import { loginPath } from "@fe-platform/session/return-url";
import {
  WORK_NAV_COOKIE,
  isWorkNavFolded,
} from "@fe-platform/ui/adapters/workNavState";
import { cookies, headers } from "next/headers";
import { redirect } from "next/navigation";
import type { ReactNode } from "react";

import { Shell } from "@/components/shell/Shell";
import { withoutSearch } from "@/features/parcels/domain/filters";
import { hasViewScope, mustChangePassword, sessions } from "@/lib/session";

export const dynamic = "force-dynamic";

export default async function ShippingLayout({
  children,
}: {
  children: ReactNode;
}) {
  const principal = await sessions.getPrincipal();
  if (!principal) {
    const path = (await headers()).get("x-pathname") ?? "/";
    return redirect(loginPath(withoutSearch(path)));
  }
  if (await mustChangePassword()) return redirect("/change-password");
  if (!hasViewScope(principal.scopes)) return redirect("/forbidden");
  const folded = isWorkNavFolded((await cookies()).get(WORK_NAV_COOKIE)?.value);
  return (
    <Shell userName={principal.name} defaultFolded={folded}>
      {children}
    </Shell>
  );
}
