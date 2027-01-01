import { labelOf } from "@fe-platform/contract/views/labels";

export { payoutBankName } from "@fe-platform/contract/views/payout-banks";

export const PAYOUT_FILTERS = [
  { status: "PENDING", label: labelOf("payoutStatus", "PENDING") },
  { status: "COMPLETED", label: labelOf("payoutStatus", "COMPLETED") },
  { status: "REJECTED", label: labelOf("payoutStatus", "REJECTED") },
] as const;

export type PayoutFilter = (typeof PAYOUT_FILTERS)[number]["status"];

export const REJECT_REASON_MAX = 200;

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

export function rejectReasonError(reason: string): string | null {
  const length = [...reason.trim()].length;
  if (length === 0) return "Vui lòng nhập lý do từ chối.";
  return length > REJECT_REASON_MAX
    ? `Lý do từ chối tối đa ${REJECT_REASON_MAX} ký tự.`
    : null;
}
