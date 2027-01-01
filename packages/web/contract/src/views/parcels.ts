import {
  type GetTrackingResponse,
  MoveRefusal,
  ParcelDirection,
  ParcelReason,
  ParcelState,
} from "../generated/platform/logistics/v1/logistics_pb";
import { isoTs } from "./orders";

type Lang = "vi" | "en";

export const SHIPPING_BRAND: Record<Lang, string> = {
  vi: "Chuồn Chuồn",
  en: "Chuồn Chuồn",
};

export const PARCEL_STATE_TEXT: Record<Lang, Record<ParcelState, string>> = {
  vi: {
    [ParcelState.UNSPECIFIED]: "Không xác định",
    [ParcelState.AWAITING_PICKUP]: "Chờ lấy hàng",
    [ParcelState.PICKED_UP]: "Đã lấy hàng",
    [ParcelState.IN_TRANSIT]: "Đang trung chuyển",
    [ParcelState.OUT_FOR_DELIVERY]: "Đang giao hàng",
    [ParcelState.DELIVERED]: "Đã giao hàng",
    [ParcelState.DELIVERY_FAILED]: "Giao không thành công",
    [ParcelState.RETURNING]: "Đang hoàn về shop",
    [ParcelState.RETURNED]: "Đã hoàn về shop",
    [ParcelState.CANCELLED]: "Đã hủy",
    [ParcelState.LOST]: "Thất lạc",
    [ParcelState.DAMAGED]: "Hư hỏng",
  },
  en: {
    [ParcelState.UNSPECIFIED]: "Unknown",
    [ParcelState.AWAITING_PICKUP]: "Awaiting pickup",
    [ParcelState.PICKED_UP]: "Picked up",
    [ParcelState.IN_TRANSIT]: "In transit",
    [ParcelState.OUT_FOR_DELIVERY]: "Out for delivery",
    [ParcelState.DELIVERED]: "Delivered",
    [ParcelState.DELIVERY_FAILED]: "Delivery failed",
    [ParcelState.RETURNING]: "Returning to shop",
    [ParcelState.RETURNED]: "Returned to shop",
    [ParcelState.CANCELLED]: "Cancelled",
    [ParcelState.LOST]: "Lost",
    [ParcelState.DAMAGED]: "Damaged",
  },
};

export const PARCEL_REASON_TEXT: Record<Lang, Record<ParcelReason, string>> = {
  vi: {
    [ParcelReason.UNSPECIFIED]: "Không xác định",
    [ParcelReason.NO_ANSWER]: "Không liên lạc được",
    [ParcelReason.REFUSED]: "Người nhận từ chối",
    [ParcelReason.WRONG_ADDRESS]: "Sai địa chỉ",
    [ParcelReason.RESCHEDULED]: "Người nhận hẹn lại",
    [ParcelReason.PICKUP_FAILED]: "Không lấy được hàng",
    [ParcelReason.OTHER]: "Lý do khác",
  },
  en: {
    [ParcelReason.UNSPECIFIED]: "Unknown",
    [ParcelReason.NO_ANSWER]: "No answer",
    [ParcelReason.REFUSED]: "Refused by the receiver",
    [ParcelReason.WRONG_ADDRESS]: "Wrong address",
    [ParcelReason.RESCHEDULED]: "Rescheduled",
    [ParcelReason.PICKUP_FAILED]: "Pickup failed",
    [ParcelReason.OTHER]: "Other reason",
  },
};

export const PARCEL_DIRECTION_TEXT: Record<
  Lang,
  Record<ParcelDirection, string>
> = {
  vi: {
    [ParcelDirection.UNSPECIFIED]: "Không xác định",
    [ParcelDirection.TO_BUYER]: "Giao đến người mua",
    [ParcelDirection.TO_SHOP]: "Trả về người bán",
  },
  en: {
    [ParcelDirection.UNSPECIFIED]: "Unknown",
    [ParcelDirection.TO_BUYER]: "To the buyer",
    [ParcelDirection.TO_SHOP]: "To the shop",
  },
};

export const MOVE_REFUSAL_TEXT: Record<Lang, Record<MoveRefusal, string>> = {
  vi: {
    [MoveRefusal.UNSPECIFIED]: "Không xác định",
    [MoveRefusal.VERSION_CHANGED]: "Kiện vừa được cập nhật, hãy xem lại",
    [MoveRefusal.MOVE_NOT_ALLOWED]:
      "Kiện không được chuyển sang trạng thái này",
    [MoveRefusal.REASON_REQUIRED]: "Cần chọn lý do",
    [MoveRefusal.NOT_FOUND]: "Không tìm thấy kiện",
  },
  en: {
    [MoveRefusal.UNSPECIFIED]: "Unknown",
    [MoveRefusal.VERSION_CHANGED]: "The parcel has changed, check it again",
    [MoveRefusal.MOVE_NOT_ALLOWED]: "The parcel cannot move to this state",
    [MoveRefusal.REASON_REQUIRED]: "A reason is required",
    [MoveRefusal.NOT_FOUND]: "Parcel not found",
  },
};

export const PARCEL_MOVE_TEXT: Record<Lang, Record<ParcelState, string>> = {
  vi: {
    [ParcelState.UNSPECIFIED]: "Không xác định",
    [ParcelState.AWAITING_PICKUP]: "Đưa về chờ lấy",
    [ParcelState.PICKED_UP]: "Xác nhận đã lấy",
    [ParcelState.IN_TRANSIT]: "Chuyển trung chuyển",
    [ParcelState.OUT_FOR_DELIVERY]: "Đi giao",
    [ParcelState.DELIVERED]: "Đã giao",
    [ParcelState.DELIVERY_FAILED]: "Giao thất bại",
    [ParcelState.RETURNING]: "Hoàn về shop",
    [ParcelState.RETURNED]: "Đã trả shop",
    [ParcelState.CANCELLED]: "Hủy kiện",
    [ParcelState.LOST]: "Báo thất lạc",
    [ParcelState.DAMAGED]: "Báo hư hỏng",
  },
  en: {
    [ParcelState.UNSPECIFIED]: "Unknown",
    [ParcelState.AWAITING_PICKUP]: "Back to awaiting pickup",
    [ParcelState.PICKED_UP]: "Confirm pickup",
    [ParcelState.IN_TRANSIT]: "Send to transit",
    [ParcelState.OUT_FOR_DELIVERY]: "Go to deliver",
    [ParcelState.DELIVERED]: "Mark delivered",
    [ParcelState.DELIVERY_FAILED]: "Mark failed",
    [ParcelState.RETURNING]: "Return to shop",
    [ParcelState.RETURNED]: "Mark returned",
    [ParcelState.CANCELLED]: "Cancel parcel",
    [ParcelState.LOST]: "Report lost",
    [ParcelState.DAMAGED]: "Report damaged",
  },
};

const RETRY_TEXT: Record<Lang, string> = {
  vi: "Giao lại",
  en: "Deliver again",
};

function textOf<K extends number>(table: Record<K, string>, value: number) {
  return table[value as K] ?? table[0 as K];
}

export function parcelStateText(value: number, lang: Lang): string {
  return textOf(PARCEL_STATE_TEXT[lang], value);
}

export function parcelReasonText(value: number, lang: Lang): string {
  return textOf(PARCEL_REASON_TEXT[lang], value);
}

export function parcelDirectionText(value: number, lang: Lang): string {
  return textOf(PARCEL_DIRECTION_TEXT[lang], value);
}

export function moveRefusalText(value: number, lang: Lang): string {
  return textOf(MOVE_REFUSAL_TEXT[lang], value);
}

export function parcelMoveText(to: number, lang: Lang, from?: number): string {
  if (
    to === ParcelState.OUT_FOR_DELIVERY &&
    from === ParcelState.DELIVERY_FAILED
  ) {
    return RETRY_TEXT[lang];
  }
  return textOf(PARCEL_MOVE_TEXT[lang], to);
}

export interface ViewTrackingStep {
  state: ParcelState;
  reason: ParcelReason;
  occurredAt: string;
}

export interface ViewTracking {
  code: string;
  direction: ParcelDirection;
  state: ParcelState;
  attempts: number;
  promisedAt: string;
  deliveredAt: string;
  steps: ViewTrackingStep[];
}

export function mapTracking(res: GetTrackingResponse): ViewTracking[] {
  return res.parcels.map((p) => ({
    code: p.code,
    direction: p.direction,
    state: p.state,
    attempts: p.attempts,
    promisedAt: isoTs(p.promisedAt),
    deliveredAt: isoTs(p.deliveredAt),
    steps: p.steps.map((s) => ({
      state: s.state,
      reason: s.reason,
      occurredAt: isoTs(s.occurredAt),
    })),
  }));
}
