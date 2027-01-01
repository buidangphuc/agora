import {
  OrderStatus,
  ReturnStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import {
  getReturnStatusText,
  orderStatusText,
} from "@fe-platform/contract/views/orders";

import { VN_OFFSET_MS } from "@/domain/dateTime";
import type { OrderListFilters, ReturnListFilters } from "@/lib/gateway/orders";

type Raw = Record<string, string | string[] | undefined>;

const MAX_VALUE = 128;
const MAX_CURSOR = 512;
const DATE_RE = /^(\d{4})-(\d{2})-(\d{2})$/;

export const ORDER_STATUS_OPTIONS = [
  {
    value: "pending",
    label: orderStatusText(OrderStatus.PENDING),
    status: OrderStatus.PENDING,
  },
  {
    value: "paid",
    label: orderStatusText(OrderStatus.PAID),
    status: OrderStatus.PAID,
  },
  {
    value: "shipped",
    label: orderStatusText(OrderStatus.SHIPPED),
    status: OrderStatus.SHIPPED,
  },
  {
    value: "completed",
    label: orderStatusText(OrderStatus.COMPLETED),
    status: OrderStatus.COMPLETED,
  },
  {
    value: "cancelled",
    label: orderStatusText(OrderStatus.CANCELLED),
    status: OrderStatus.CANCELLED,
  },
] as const;

export const RETURN_STATUS_TABS = [
  {
    value: "pending",
    label: getReturnStatusText(ReturnStatus.PENDING),
    status: ReturnStatus.PENDING,
  },
  {
    value: "approved",
    label: getReturnStatusText(ReturnStatus.APPROVED),
    status: ReturnStatus.APPROVED,
  },
  {
    value: "rejected",
    label: getReturnStatusText(ReturnStatus.REJECTED),
    status: ReturnStatus.REJECTED,
  },
  {
    value: "decided",
    label: getReturnStatusText(ReturnStatus.REFUND_DECIDED),
    status: ReturnStatus.REFUND_DECIDED,
  },
  {
    value: "closed",
    label: getReturnStatusText(ReturnStatus.CLOSED),
    status: ReturnStatus.CLOSED,
  },
] as const;

export type OrderFilterError = "date" | "period" | "status";

export interface FilterParams {
  order_id?: string;
  buyer_id?: string;
  seller_id?: string;
  status?: string;
  from?: string;
  to?: string;
}

function clean(raw: string | string[] | undefined, max = MAX_VALUE) {
  const v = (Array.isArray(raw) ? raw[0] : raw)?.trim().slice(0, max);
  return v ? v : undefined;
}

function vnDayStart(ymd: string, dayShift: number): Date | null {
  const m = DATE_RE.exec(ymd);
  if (!m) return null;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const check = new Date(Date.UTC(y, mo - 1, d));
  if (check.getUTCMonth() !== mo - 1 || check.getUTCDate() !== d) return null;
  return new Date(Date.UTC(y, mo - 1, d + dayShift) - VN_OFFSET_MS);
}

function ids(sp: Raw, params: FilterParams) {
  const filters = {
    orderId: clean(sp.order_id),
    buyerId: clean(sp.buyer_id),
    sellerId: clean(sp.seller_id),
  };
  params.order_id = filters.orderId;
  params.buyer_id = filters.buyerId;
  params.seller_id = filters.sellerId;
  return filters;
}

export function parseOrderFilters(sp: Raw) {
  const params: FilterParams = {};
  const filters: OrderListFilters = ids(sp, params);
  let error: OrderFilterError | undefined;

  const status = clean(sp.status);
  if (status) {
    const known = ORDER_STATUS_OPTIONS.find((o) => o.value === status);
    if (known) {
      params.status = status;
      filters.status = known.status;
    } else error = "status";
  }
  for (const [key, field, shift] of [
    ["from", "createdFrom", 0],
    ["to", "createdTo", 1],
  ] as const) {
    const day = clean(sp[key]);
    if (!day) continue;
    params[key] = day;
    const at = vnDayStart(day, shift);
    if (at) filters[field] = at;
    else error = "date";
  }
  if (
    !error &&
    filters.createdFrom &&
    filters.createdTo &&
    filters.createdTo <= filters.createdFrom
  ) {
    error = "period";
  }
  return { filters, params, cursor: clean(sp.cursor, MAX_CURSOR) ?? "", error };
}

export function parseReturnFilters(sp: Raw) {
  const params: FilterParams = {};
  const tab =
    RETURN_STATUS_TABS.find((t) => t.value === clean(sp.status)) ??
    RETURN_STATUS_TABS[0];
  const filters: ReturnListFilters = { ...ids(sp, params), status: tab.status };
  params.status = tab.value;
  return {
    filters,
    params,
    status: tab.value,
    cursor: clean(sp.cursor, MAX_CURSOR) ?? "",
  };
}

export function listHref(path: string, params: FilterParams, cursor = "") {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
  if (cursor) q.set("cursor", cursor);
  const query = q.toString();
  return query ? `${path}?${query}` : path;
}

export const orderHref = (id: string) =>
  `/admin/orders/${encodeURIComponent(id)}`;
