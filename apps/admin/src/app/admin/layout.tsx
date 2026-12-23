import { redirect } from "next/navigation";
import type { ReactNode } from "react";

import { AdminShell } from "@/components/shell/AdminShell";
import { Forbidden } from "@/components/shell/Forbidden";
import { ADMIN_SCOPE } from "@/components/shell/nav";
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
  if (!principal.scopes.includes(ADMIN_SCOPE)) return <Forbidden />;
  return (
    <AdminShell userName={principal.name} scopes={principal.scopes}>
      {children}
    </AdminShell>
  );
}
