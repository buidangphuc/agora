import type { PayoutView } from "@/lib/gateway/payouts";
import { labelOf } from "@fe-platform/contract/views/labels";

export { payoutBankName } from "@fe-platform/contract/views/payout-banks";

const STATUSES = [
  "PENDING",
  "PROCESSING",
  "COMPLETED",
  "FAILED",
  "REJECTED",
] as const;

export type PayoutFilter = (typeof STATUSES)[number] | "UNCLAIMED";

export const PAYOUT_FILTERS: { status: PayoutFilter; label: string }[] = [
  ...STATUSES.map((status) => ({
    status,
    label: labelOf("payoutStatusStaff", status),
  })),
  { status: "UNCLAIMED", label: "Tiền trả về không có chủ" },
];

export function payoutView(filter: PayoutFilter): PayoutView {
  return filter === "UNCLAIMED" ? { unclaimed: true } : { status: filter };
}

const MAX_CURSOR = 512;
const VISIBLE_DIGITS = 4;

type Raw = Record<string, string | string[] | undefined>;

function first(v: string | string[] | undefined): string {
  const s = Array.isArray(v) ? v[0] : v;
  return typeof s === "string" ? s.trim() : "";
}

export function parsePayoutParams(sp: Raw): {
  status: PayoutFilter;
  cursor: string;
} {
  const wanted = first(sp.status).toUpperCase();
  const cursor = first(sp.cursor);
  return {
    status:
      PAYOUT_FILTERS.find((f) => f.status === wanted)?.status ?? "PENDING",
    cursor: cursor.length <= MAX_CURSOR ? cursor : "",
  };
}

export function payoutsHref(status: PayoutFilter, cursor = ""): string {
  const q = new URLSearchParams({ status: status.toLowerCase() });
  if (cursor) q.set("cursor", cursor);
  return `/admin/payouts?${q.toString()}`;
}

export function maskAccountNumber(number: string): string {
  const hidden = number.length - VISIBLE_DIGITS;
  return hidden > 0
    ? "*".repeat(hidden) + number.slice(hidden)
    : "*".repeat(number.length);
}
