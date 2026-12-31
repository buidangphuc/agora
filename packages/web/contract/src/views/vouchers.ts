import {
  DiscountType,
  VoucherScope,
} from "../generated/platform/promotion/v1/promotion_pb";

export function discountTypeText(t: DiscountType): string {
  switch (t) {
    case DiscountType.PERCENT:
      return "Giảm %";
    case DiscountType.FIXED:
      return "Giảm tiền";
    default:
      return "Không xác định";
  }
}

export function voucherScopeText(s: VoucherScope): string {
  switch (s) {
    case VoucherScope.SHOP:
      return "Shop";
    case VoucherScope.PLATFORM:
      return "Toàn sàn";
    default:
      return "Không xác định";
  }
}

export type VoucherState =
  | "upcoming"
  | "active"
  | "ended"
  | "exhausted"
  | "stopped";

export const VOUCHER_STATE_TEXT: Record<VoucherState, string> = {
  upcoming: "Chưa bắt đầu",
  active: "Đang chạy",
  ended: "Đã kết thúc",
  exhausted: "Hết lượt",
  stopped: "Đã ngừng",
};

export function voucherState(
  v: {
    active: boolean;
    startsAt: string;
    endsAt: string;
    used: number;
    quota: number;
  },
  now: Date,
): VoucherState {
  if (!v.active) return "stopped";
  const t = now.getTime();
  if (v.endsAt && new Date(v.endsAt).getTime() <= t) return "ended";
  if (v.quota > 0 && v.used >= v.quota) return "exhausted";
  if (v.startsAt && new Date(v.startsAt).getTime() > t) return "upcoming";
  return "active";
}
