import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { notFound } from "next/navigation";
import type { ReactNode } from "react";

import { getPrincipal } from "@/lib/gateway/session";

import { loadAttempt } from "../../data";

export default async function MockProviderLayout({
  children,
  params,
}: {
  children: ReactNode;
  params: Promise<{ attemptId: string }>;
}) {
  const { attemptId } = await params;
  if (!getPrincipal()) {
    redirectGuestToLogin(`/checkout/pay/mock/${encodeURIComponent(attemptId)}`);
  }
  if (!(await loadAttempt(attemptId))) notFound();
  return children;
}
