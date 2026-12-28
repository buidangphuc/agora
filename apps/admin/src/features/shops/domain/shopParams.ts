import type { ShopFilters, ShopStatusName } from "@/lib/gateway/shops";

export const SHOPS_PATH = "/admin/shops";
export const SHOP_REASON_MAX = 500;

export const SHOP_STATUS_LABELS: Record<ShopStatusName, string> = {
  active: "Đang bán",
  closed: "Đã đóng",
  suspended: "Tạm dừng",
};

type Params = Record<string, string | string[] | undefined>;

const first = (raw: string | string[] | undefined, max: number) =>
  ((Array.isArray(raw) ? raw[0] : raw)?.trim() ?? "").slice(0, max);

export function parseShopFilters(params: Params): ShopFilters {
  const status = first(params.status, 16);
  return {
    query: first(params.q, 80),
    ownerId: first(params.owner, 128),
    status: Object.hasOwn(SHOP_STATUS_LABELS, status)
      ? (status as ShopStatusName)
      : "",
    cursor: first(params.cursor, 256),
  };
}

export function shopsHref(filters: ShopFilters, cursor = ""): string {
  const q = new URLSearchParams();
  if (filters.query) q.set("q", filters.query);
  if (filters.ownerId) q.set("owner", filters.ownerId);
  if (filters.status) q.set("status", filters.status);
  if (cursor) q.set("cursor", cursor);
  return q.size ? `${SHOPS_PATH}?${q.toString()}` : SHOPS_PATH;
}

export function shopReasonError(reason: string): string | null {
  const length = [...reason.trim()].length;
  if (length === 0) return "Vui lòng nhập lý do.";
  return length > SHOP_REASON_MAX
    ? `Lý do tối đa ${SHOP_REASON_MAX} ký tự.`
    : null;
}
