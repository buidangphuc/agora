import { redirect } from "next/navigation";

import { hasViewScope, mustChangePassword, sessions } from "@/lib/session";

export const dynamic = "force-dynamic";

export default async function HomePage() {
  const principal = await sessions.getPrincipal();
  if (!principal) return redirect("/login");
  if (await mustChangePassword()) return redirect("/change-password");
  redirect(hasViewScope(principal.scopes) ? "/overview" : "/forbidden");
}
