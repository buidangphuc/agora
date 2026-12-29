const TABS = ["disputes", "referral"] as const;

export type CasesTab = (typeof TABS)[number];

export interface CasesParams {
  tab: CasesTab;
  cursor: string;
}

type Raw = Record<string, string | string[] | undefined>;

const MAX_CURSOR = 256;

function first(v: string | string[] | undefined): string {
  const s = Array.isArray(v) ? v[0] : v;
  return typeof s === "string" ? s.trim() : "";
}

// Never throws: an unknown tab falls back to disputes.
export function parseCasesParams(sp: Raw): CasesParams {
  const tab = first(sp.tab);
  return {
    tab: TABS.find((t) => t === tab) ?? "disputes",
    cursor: first(sp.cursor).slice(0, MAX_CURSOR),
  };
}
