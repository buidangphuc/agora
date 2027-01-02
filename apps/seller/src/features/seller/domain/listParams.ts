/**
 * URL state of the seller list pages (`?q=&status=&page=`). Every value falls
 * back to a safe default: an invalid URL never throws.
 */
export type SearchParams = Record<string, string | string[] | undefined>;

export interface ListParams {
  q: string;
  status: string;
  page: number;
  cursor: string;
  back?: string[];
}

export const DEFAULT_STATUS = "all";
export const MAX_QUERY_LENGTH = 100;
const MAX_PAGE = 1000;

function first(value: string | string[] | undefined): string {
  return (Array.isArray(value) ? value[0] : value) ?? "";
}

function wayBack(cursor: string, value: string | string[] | undefined) {
  const back = [value ?? []].flat().filter(Boolean);
  return cursor && back.length > 0 ? { back } : {};
}

export function cursorParams(
  at: { cursor: string; back?: string[]; page?: number | string },
  fixed: Record<string, string | undefined>,
): URLSearchParams {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(fixed)) {
    if (!value || (key === "status" && value === DEFAULT_STATUS)) continue;
    search.set(key, value);
  }
  if (!at.cursor) return search;
  search.set("cursor", at.cursor);
  for (const cursor of at.back ?? []) search.append("back", cursor);
  if (at.page !== undefined) search.set("page", String(at.page));
  return search;
}

/**
 * Parse q, status and page. `statuses` lists the accepted status values
 * (besides "all"); anything else becomes "all". `page` must be an integer
 * >= 1, otherwise 1.
 */
export function parseListParams(
  searchParams: SearchParams = {},
  statuses: readonly string[] = [],
): ListParams {
  const q = first(searchParams.q).trim().slice(0, MAX_QUERY_LENGTH);
  const rawStatus = first(searchParams.status);
  const status = statuses.includes(rawStatus) ? rawStatus : DEFAULT_STATUS;
  const rawPage = first(searchParams.page);
  const parsed = /^\d+$/.test(rawPage) ? Number.parseInt(rawPage, 10) : 1;
  const page = Math.min(MAX_PAGE, Math.max(1, parsed));
  const cursor = first(searchParams.cursor);
  return { q, status, page, cursor, ...wayBack(cursor, searchParams.back) };
}

/** `/path?q=..&status=..&page=..` omitting empty and default values. */
export function buildListHref(basePath: string, params: object): string {
  const qs = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null || value === "") continue;
    if (key === "status" && value === DEFAULT_STATUS) continue;
    if (key === "page" && Number(value) <= 1) continue;
    qs.set(key, String(value));
  }
  const text = qs.toString();
  return text ? `${basePath}?${text}` : basePath;
}

/** Items of the 1-based `page` of a fully fetched list. */
export function slicePage<T>(items: T[], page: number, pageSize: number): T[] {
  const start = (Math.max(1, page) - 1) * pageSize;
  return items.slice(start, start + pageSize);
}

export const MARKETING_TABS = ["voucher", "flashsale"] as const;
export type MarketingTab = (typeof MARKETING_TABS)[number];
export const CAMPAIGN_STATUSES = [
  "scheduled",
  "active",
  "ended",
  "cancelled",
] as const;

export interface MarketingParams {
  tab: MarketingTab;
  cursor: string;
  status: string;
  back?: string[];
  page?: string;
}

/** `?tab=&cursor=&status=` of the marketing hub; unknown values fall back. */
export function parseMarketingParams(
  searchParams: SearchParams = {},
): MarketingParams {
  const rawTab = first(searchParams.tab);
  const tab = (MARKETING_TABS as readonly string[]).includes(rawTab)
    ? (rawTab as MarketingTab)
    : "voucher";
  const rawStatus = first(searchParams.status);
  const status = (CAMPAIGN_STATUSES as readonly string[]).includes(rawStatus)
    ? rawStatus
    : DEFAULT_STATUS;
  const cursor = first(searchParams.cursor);
  const page = first(searchParams.page);
  return {
    tab,
    cursor,
    status,
    ...wayBack(cursor, searchParams.back),
    ...(cursor && page ? { page } : {}),
  };
}
