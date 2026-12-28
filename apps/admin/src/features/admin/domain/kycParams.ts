export type KycStatus = "PENDING" | "VERIFIED" | "REJECTED";

const STATUSES: readonly KycStatus[] = ["PENDING", "VERIFIED", "REJECTED"];
const MAX_CURSOR = 256;

type Value = string | string[] | undefined;

const first = (v: Value) => (Array.isArray(v) ? v[0] : v)?.trim() ?? "";

export function parseKycStatus(raw: Value): KycStatus {
  const s = first(raw).toUpperCase() as KycStatus;
  return STATUSES.includes(s) ? s : "PENDING";
}

export function parseKycParams(sp: Record<string, Value>): {
  status: KycStatus;
  cursor: string;
} {
  return {
    status: parseKycStatus(sp.status),
    cursor: first(sp.cursor).slice(0, MAX_CURSOR),
  };
}

export function kycHref(status: KycStatus, cursor = ""): string {
  const q = new URLSearchParams({ status: status.toLowerCase() });
  if (cursor) q.set("cursor", cursor);
  return `/admin/kyc?${q.toString()}`;
}
