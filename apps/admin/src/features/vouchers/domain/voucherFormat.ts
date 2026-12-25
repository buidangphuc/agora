import { formatVnDayFirst } from "@/domain/dateTime";
import type { VoucherView } from "@/lib/gateway/vouchers";

export type VoucherState =
  | "upcoming"
  | "active"
  | "ended"
  | "exhausted"
  | "stopped";

export const STATE_LABEL: Record<VoucherState, string> = {
  upcoming: "Chưa bắt đầu",
  active: "Đang chạy",
  ended: "Đã kết thúc",
  exhausted: "Hết lượt",
  stopped: "Đã ngừng",
};

export const SCOPE_LABEL: Record<VoucherView["scope"], string> = {
  platform: "Toàn sàn",
  shop: "Cửa hàng",
  unspecified: "Không xác định",
};

export function formatVnDateTime(iso: string): string {
  if (!iso) return "Không đặt";
  return formatVnDayFirst(iso) ?? iso;
}

export function describeUsage(v: Pick<VoucherView, "used" | "quota">): string {
  return v.quota > 0 ? `${v.used} / ${v.quota}` : `${v.used} / không giới hạn`;
}

export function voucherState(
  v: Pick<VoucherView, "startsAt" | "endsAt" | "used" | "quota" | "active">,
  now: Date,
): VoucherState {
  if (!v.active) return "stopped";
  const t = now.getTime();
  if (v.endsAt && new Date(v.endsAt).getTime() <= t) return "ended";
  if (v.quota > 0 && v.used >= v.quota) return "exhausted";
  if (v.startsAt && new Date(v.startsAt).getTime() > t) return "upcoming";
  return "active";
}

export function isDeletable(
  v: Pick<
    VoucherView,
    "scope" | "startsAt" | "endsAt" | "used" | "quota" | "active"
  >,
  now: Date,
): boolean {
  const state = voucherState(v, now);
  return v.scope !== "shop" && (state === "stopped" || state === "ended");
}

export function voucherHref(code: string): string {
  return `/admin/vouchers/${encodeURIComponent(code)}`;
}
