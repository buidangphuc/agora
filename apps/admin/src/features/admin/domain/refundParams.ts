import {
  ProviderRefundError,
  ProviderRefundStatus,
  UnmatchedMoneyReason,
} from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

export const REFUND_FILTERS = [
  { name: "failed", label: "Cần xử lý" },
  { name: "unmatched", label: "Tiền không khớp đơn" },
  { name: "all", label: "Tất cả" },
] as const;

export type RefundFilter = (typeof REFUND_FILTERS)[number]["name"];

export const REFUND_NOTE_MAX = 200;
export const BANK_REFERENCE_MAX = 64;
const MAX_CURSOR = 1024;
const MAX_ORDER_ID = 64;

type Raw = Record<string, string | string[] | undefined>;

const first = (v: string | string[] | undefined): string =>
  (Array.isArray(v) ? v[0] : v)?.trim() ?? "";

export function parseRefundParams(sp: Raw): {
  filter: RefundFilter;
  cursor: string;
  order: string;
} {
  const wanted = first(sp.filter).toLowerCase();
  const cursor = first(sp.cursor);
  const order = first(sp.order);
  return {
    order: order.length <= MAX_ORDER_ID ? order : "",
    filter: REFUND_FILTERS.find((f) => f.name === wanted)?.name ?? "failed",
    cursor: cursor.length <= MAX_CURSOR ? cursor : "",
  };
}

export function refundsHref(
  filter: RefundFilter,
  cursor = "",
  order = "",
): string {
  const q = new URLSearchParams(order ? { order } : { filter });
  if (cursor) q.set("cursor", cursor);
  return `/admin/payouts/refunds?${q.toString()}`;
}

const REASONS: Record<UnmatchedMoneyReason, string> = {
  [UnmatchedMoneyReason.UNSPECIFIED]: "Hoàn tiền của đơn hàng",
  [UnmatchedMoneyReason.ORDER_CANCELLED]: "Đơn đã hủy trước khi nhận tiền",
  [UnmatchedMoneyReason.ORDER_NOT_PENDING]: "Đơn không còn chờ thanh toán",
  [UnmatchedMoneyReason.ALREADY_PAID]: "Đơn đã được thanh toán trước đó",
  [UnmatchedMoneyReason.WRONG_AMOUNT]: "Sai số tiền",
  [UnmatchedMoneyReason.DUPLICATE_PAYMENT]: "Người mua trả tiền hai lần",
  [UnmatchedMoneyReason.UNKNOWN_ATTEMPT]: "Không rõ phiên thanh toán",
};

export function refundReasonText(reason: UnmatchedMoneyReason): string {
  return REASONS[reason] ?? "Chưa xác định";
}

export function refundStatusText(
  status: ProviderRefundStatus,
  paidByHand: boolean,
): string {
  switch (status) {
    case ProviderRefundStatus.REQUESTED:
      return "Chờ gửi";
    case ProviderRefundStatus.SENT:
      return "Đang chuyển";
    case ProviderRefundStatus.SUCCEEDED:
      return paidByHand ? "Đã trả thủ công" : "Đã hoàn";
    case ProviderRefundStatus.FAILED:
      return "Thất bại";
    default:
      return "Chưa xác định";
  }
}

export function refundNeedsDecision(status: ProviderRefundStatus): boolean {
  return status === ProviderRefundStatus.FAILED;
}

export function refundNoteError(note: string): string | null {
  const length = [...note.trim()].length;
  if (length === 0) return "Vui lòng nhập ghi chú, ví dụ mã giao dịch.";
  return length > REFUND_NOTE_MAX
    ? `Ghi chú tối đa ${REFUND_NOTE_MAX} ký tự.`
    : null;
}

export function bankReferenceError(reference: string): string | null {
  const length = [...reference.trim()].length;
  if (length === 0) return "Vui lòng nhập mã giao dịch ngân hàng.";
  return length > BANK_REFERENCE_MAX
    ? `Mã giao dịch ngân hàng tối đa ${BANK_REFERENCE_MAX} ký tự.`
    : null;
}

export function refundFailureText(
  error: ProviderRefundError,
  tries: number,
): string {
  if (error === ProviderRefundError.UNSPECIFIED) return "";
  return `${tries} lần thử, ${labelOf("providerRefundError", ProviderRefundError[error])}`;
}
