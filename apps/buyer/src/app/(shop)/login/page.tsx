import type { Metadata } from "next";

import { AuthPanel } from "@/features/auth/AuthPanel";
import { LoginForm } from "@/features/auth/LoginForm";
import { safeReturnUrl } from "@fe-platform/session/return-url";

export const metadata: Metadata = {
  referrer: "no-referrer",
};

export default async function LoginPage({
  searchParams,
}: {
  searchParams: Promise<{ [key: string]: string | string[] | undefined }>;
}) {
  const sp = await searchParams;
  const raw = typeof sp.next === "string" ? sp.next : sp.returnUrl;
  const candidate = typeof raw === "string" ? raw : "";
  const safe = safeReturnUrl(candidate);
  const returnUrl = candidate !== "" && safe === candidate ? safe : undefined;
  return (
    <AuthPanel
      title="Đăng nhập"
      description="Chào mừng trở lại. Đăng nhập để tiếp tục mua sắm."
    >
      <LoginForm returnUrl={returnUrl} />
    </AuthPanel>
  );
}
