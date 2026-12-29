export type ReportFilter = "OPEN" | "ACTIONED" | "DISMISSED";

export interface ReportParams {
  status: ReportFilter;
  cursor: string;
}

type Raw = Record<string, string | string[] | undefined>;

const MAX_CURSOR = 256;

function first(v: string | string[] | undefined): string {
  const s = Array.isArray(v) ? v[0] : v;
  return typeof s === "string" ? s.trim() : "";
}

// Never throws: an unknown status falls back to OPEN.
export function parseReportParams(sp: Raw): ReportParams {
  const status = first(sp.status);
  return {
    status: status === "ACTIONED" || status === "DISMISSED" ? status : "OPEN",
    cursor: first(sp.cursor).slice(0, MAX_CURSOR),
  };
}
