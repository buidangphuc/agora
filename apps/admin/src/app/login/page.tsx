import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { landingFor, startPageFor } from "@/domain/areas";
import { LoginForm } from "@/features/auth/LoginForm";
import { getPrincipal } from "@/lib/gateway/session";
import { safeReturnUrl } from "@fe-platform/session/return-url";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const metadata: Metadata = {
  title: "Đăng nhập quản trị",
  referrer: "no-referrer",
};

function safeParam(raw: string | string[] | undefined): string | undefined {
  const candidate = typeof raw === "string" ? raw : "";
  return candidate !== "" && safeReturnUrl(candidate) === candidate
    ? candidate
    : undefined;
}

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const sp = await searchParams;
  const returnUrl =
    typeof sp.next === "string" ? safeParam(sp.next) : safeParam(sp.returnUrl);
  const scopes = getPrincipal()?.scopes ?? [];
  if (startPageFor(scopes) !== null) {
    redirect(landingFor(scopes, returnUrl ?? "/"));
  }
  return (
    <main className="mx-auto w-full max-w-page space-y-6 px-4 py-10">
      <div className="text-center">
        <PageHeader app="work" title="Đăng nhập" />
      </div>
      <LoginForm returnUrl={returnUrl ?? "/"} />
    </main>
  );
}
