import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { notFound } from "next/navigation";

import { PaymentOutcome } from "@/features/payment/PaymentOutcome";
import { attemptOutcome } from "@/features/payment/domain/attemptOutcome";
import { getPrincipal } from "@/lib/gateway/session";

import { loadAttempt } from "../data";

export const dynamic = "force-dynamic";

export default async function PaymentReturnPage({
  searchParams,
}: {
  searchParams: Promise<{ attempt?: string | string[] }>;
}) {
  const { attempt: raw } = await searchParams;
  const attemptId = typeof raw === "string" ? raw : "";
  if (!getPrincipal()) {
    redirectGuestToLogin(
      `/checkout/pay/return?attempt=${encodeURIComponent(attemptId)}`,
    );
  }
  const attempt = attemptId ? await loadAttempt(attemptId) : null;
  if (!attempt) notFound();
  return (
    <section className="mx-auto w-full min-w-0 max-w-xl py-6 md:py-10">
      <PaymentOutcome
        attemptId={attempt.id}
        orderId={attempt.items[0]?.orderId ?? ""}
        initial={attemptOutcome(attempt)}
      />
    </section>
  );
}
