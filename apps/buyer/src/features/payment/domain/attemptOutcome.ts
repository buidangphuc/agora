import {
  PaymentAttemptStatus,
  PaymentStatus,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";

export type AttemptOutcome =
  | "waiting"
  | "paid"
  | "partly"
  | "unused"
  | "failed"
  | "expired"
  | "replaced";

interface AttemptState {
  status: PaymentAttemptStatus;
  confirming: boolean;
  items: { status: PaymentStatus }[];
}

const PAID: ReadonlySet<PaymentStatus> = new Set([
  PaymentStatus.PAID,
  PaymentStatus.PARTIALLY_REFUNDED,
  PaymentStatus.REFUNDED,
]);

export function attemptOutcome(attempt: AttemptState): AttemptOutcome {
  if (attempt.confirming) return "waiting";
  const paid = attempt.items.filter((i) => PAID.has(i.status));
  if (attempt.items.length > 0 && paid.length === attempt.items.length) {
    return "paid";
  }
  switch (attempt.status) {
    case PaymentAttemptStatus.SETTLED:
      return paid.length > 0 ? "partly" : "unused";
    case PaymentAttemptStatus.FAILED:
      return "failed";
    case PaymentAttemptStatus.EXPIRED:
      return "expired";
    case PaymentAttemptStatus.SUPERSEDED:
      return "replaced";
    default:
      return "waiting";
  }
}

export function isPaymentPage(url: string): boolean {
  return /^\/(?![/\\])/.test(url) || /^https:\/\/[^/]/.test(url);
}
