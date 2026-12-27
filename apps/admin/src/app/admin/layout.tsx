import { redirect } from "next/navigation";
import type { ReactNode } from "react";

import { AdminShell } from "@/components/shell/AdminShell";
import { Forbidden } from "@/components/shell/Forbidden";
import { NoPermission } from "@/components/shell/NoPermission";
import { PAGES, startPageFor } from "@/domain/areas";
import { mustChangePassword } from "@/lib/gateway/scopes";
import { getPrincipal } from "@/lib/gateway/session";
import { redirectGuestToLoginFromHeader } from "@fe-platform/session/guest-guard";

export const dynamic = "force-dynamic";

export default async function AdminLayout({
  children,
}: {
  children: ReactNode;
}) {
  const principal = getPrincipal();
  if (!principal) return redirectGuestToLoginFromHeader();
  if (mustChangePassword(principal)) return redirect("/change-password");
  const { scopes } = principal;
  if (startPageFor(scopes) === null) return <NoPermission />;
  const opensAdmin = PAGES.some(
    (p) =>
      p.path.startsWith("/admin") && p.scopes.some((s) => scopes.includes(s)),
  );
  if (!opensAdmin) return <Forbidden />;
  return (
    <AdminShell userName={principal.name} scopes={principal.scopes}>
      {children}
    </AdminShell>
  );
}
