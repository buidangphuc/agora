import {
  DiscountType,
  VoucherScope,
} from "../generated/platform/promotion/v1/promotion_pb";
import { type Language, labelOf } from "./labels";

export function discountTypeText(t: DiscountType, language?: Language): string {
  return labelOf("discountType", DiscountType[t], language);
}

export function voucherScopeText(s: VoucherScope, language?: Language): string {
  return labelOf("voucherScope", VoucherScope[s], language);
}

export type VoucherState =
  | "upcoming"
  | "active"
  | "ended"
  | "exhausted"
  | "stopped";

export function voucherStateText(
  state: VoucherState,
  language?: Language,
): string {
  return labelOf("voucherState", state, language);
}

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
