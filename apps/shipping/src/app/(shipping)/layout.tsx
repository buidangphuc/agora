import { loginPath } from "@fe-platform/session/return-url";
import { headers } from "next/headers";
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
  return <Shell userName={principal.name}>{children}</Shell>;
}
