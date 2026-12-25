const TABS = ["reports", "queue", "kyc", "referral", "cod"] as const;

export type CasesTab = (typeof TABS)[number];
export type CasesStatus = "OPEN" | "ACTIONED" | "DISMISSED";

export interface CasesParams {
  tab: CasesTab;
  status: CasesStatus;
  cursor: string;
}

type Raw = Record<string, string | string[] | undefined>;

const MAX_CURSOR = 256;

function first(v: string | string[] | undefined): string {
  const s = Array.isArray(v) ? v[0] : v;
  return typeof s === "string" ? s.trim() : "";
}

// Never throws: unknown tab or status fall back to reports / OPEN.
export function parseCasesParams(sp: Raw): CasesParams {
  const tab = first(sp.tab);
  const status = first(sp.status);
  return {
    tab: TABS.find((t) => t === tab) ?? "reports",
    status: status === "ACTIONED" || status === "DISMISSED" ? status : "OPEN",
    cursor: first(sp.cursor).slice(0, MAX_CURSOR),
  };
}

export type KycStatus = "PENDING" | "VERIFIED" | "REJECTED";

export function parseKycStatus(raw: string | string[] | undefined): KycStatus {
  const s = first(raw).toUpperCase();
  return s === "VERIFIED" || s === "REJECTED" ? s : "PENDING";
}
