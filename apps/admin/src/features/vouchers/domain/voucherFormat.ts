import { formatVnDayFirst } from "@/domain/dateTime";
import type { VoucherView } from "@/lib/gateway/vouchers";
import { voucherState } from "@fe-platform/contract/views/vouchers";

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
