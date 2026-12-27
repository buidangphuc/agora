import { redirect } from "next/navigation";

import { startPageFor } from "@/domain/areas";
import { mustChangePassword } from "@/lib/gateway/scopes";
import { getPrincipal } from "@/lib/gateway/session";

export const dynamic = "force-dynamic";

export default function HomePage() {
  const principal = getPrincipal();
  if (!principal) return redirect("/login");
  if (mustChangePassword(principal)) return redirect("/change-password");
  redirect(startPageFor(principal.scopes) ?? "/no-permission");
}
