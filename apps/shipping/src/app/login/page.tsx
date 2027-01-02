import { safeReturnUrl } from "@fe-platform/session/return-url";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { LoginForm } from "@/features/auth/LoginForm";
import { hasViewScope, mustChangePassword, sessions } from "@/lib/session";

export const metadata: Metadata = {
  title: "Đăng nhập",
  referrer: "no-referrer",
};

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const params = await searchParams;
  const raw = params.next ?? params.returnUrl;
  const returnUrl = safeReturnUrl(typeof raw === "string" ? raw : "");
  const principal = params.expired ? null : await sessions.getPrincipal();
  if (principal) {
    if (await mustChangePassword()) redirect("/change-password");
    if (hasViewScope(principal.scopes)) {
      redirect(returnUrl === "/" ? "/overview" : returnUrl);
    }
  }
  return (
    <main className="mx-auto w-full max-w-page space-y-6 px-4 py-10">
      <PageHeader app="work" title="Đăng nhập" />
      <LoginForm returnUrl={returnUrl} />
    </main>
  );
}
