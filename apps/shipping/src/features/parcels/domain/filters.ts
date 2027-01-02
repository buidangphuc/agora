import { Timestamp } from "@bufbuild/protobuf";
import {
  cursorHref,
  readCursorPage,
} from "@fe-platform/ui/adapters/cursorStack";

import { STATES } from "./moves";

export const PAGE_SIZE = 50;

export interface ParcelFilters {
  state: number;
  province: number;
  shopId: string;
  from: string;
  to: string;
  late: boolean;
  stuck: boolean;
  search: string;
  pageToken: string;
}

export type SearchParams = Record<string, string | string[] | undefined>;

const DATE = /^\d{4}-\d{2}-\d{2}$/;
const DAY_MS = 24 * 60 * 60 * 1000;

export function parseFilters(params: SearchParams): ParcelFilters {
  const text = (key: string) => {
    const value = params[key];
    return typeof value === "string" ? value.trim() : "";
  };
  const date = (key: string) => (DATE.test(text(key)) ? text(key) : "");
  const state = Number(text("state"));
  const province = Number(text("to_province"));
  return {
    state: STATES.includes(state) ? state : 0,
    province: Number.isInteger(province) && province > 0 ? province : 0,
    shopId: text("shop_id"),
    from: date("created_from"),
    to: date("created_to"),
    late: text("late") === "on",
    stuck: text("stuck") === "on",
    search: text("search"),
    pageToken: text("cursor"),
  };
}

export function listHref(
  filters: ParcelFilters,
  changes: Partial<ParcelFilters> = {},
): string {
  const next = { ...filters, ...changes };
  const entries: [string, string][] = [
    ["state", next.state ? String(next.state) : ""],
    ["to_province", next.province ? String(next.province) : ""],
    ["shop_id", next.shopId],
    ["created_from", next.from],
    ["created_to", next.to],
    ["late", next.late ? "on" : ""],
    ["stuck", next.stuck ? "on" : ""],
    ["search", next.search],
    ["cursor", next.pageToken],
  ];
  const query = new URLSearchParams(
    entries.filter(([, value]) => value !== ""),
  ).toString();
  return query ? `/parcels?${query}` : "/parcels";
}

function startOfDay(date: string, addDays = 0): Timestamp | undefined {
  const at = new Date(`${date}T00:00:00+07:00`).getTime();
  return Number.isNaN(at)
    ? undefined
    : Timestamp.fromDate(new Date(at + addDays * DAY_MS));
}

export function listRequest(filters: ParcelFilters) {
  return {
    states: filters.state ? [filters.state] : [],
    toProvince: filters.province,
    shopId: filters.shopId,
    createdFrom: startOfDay(filters.from),
    createdTo: startOfDay(filters.to, 1),
    lateOnly: filters.late,
    stuckOnly: filters.stuck,
    search: filters.search,
    pageSize: PAGE_SIZE,
    pageToken: filters.pageToken,
  };
}

export function pageParams(filters: ParcelFilters, params: SearchParams) {
  const query = listHref(filters, { pageToken: "" }).split("?")[1] ?? "";
  const { cursor, back, page } = params;
  return {
    ...Object.fromEntries(new URLSearchParams(query)),
    cursor,
    back,
    page,
  };
}

export function listAddress(
  filters: ParcelFilters,
  params: SearchParams,
): string {
  if (filters.search) {
    return listHref(filters, { search: "", pageToken: "" });
  }
  const query = pageParams(filters, params);
  return cursorHref("/parcels", query, readCursorPage(query));
}

export function listPathFrom(from: string | string[] | undefined): string {
  if (typeof from !== "string") return "/parcels";
  if (from === "/incidents") return from;
  return from === "/parcels" || from.startsWith("/parcels?")
    ? withoutSearch(from)
    : "/parcels";
}

export function withoutSearch(path: string): string {
  const url = new URL(path, "http://app.invalid");
  url.searchParams.delete("search");
  return `${url.pathname}${url.search}`;
}
