import {
  OrderStatus,
  ReturnReason,
  ReturnRejectReason,
  SagaStepKind,
  SagaStepStatus,
  UndoChannel,
  UndoKind,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import type { ViewOrder } from "@fe-platform/contract/views/orders";
import type { ViewUndo } from "@fe-platform/contract/views/undos";

export type ReturnDecision = "approve" | "reject" | "refund";

export { orderStateText } from "@fe-platform/contract/views/orders";

export const sagaStepTitle = (kind: SagaStepKind) =>
  labelOf("sagaStepKind", SagaStepKind[kind]);

export const sagaStepState = (status: SagaStepStatus) =>
  labelOf("sagaStepStatus", SagaStepStatus[status]);

export const HANGS_AFTER_DAYS = 14;

const HANGS_AFTER_MS = HANGS_AFTER_DAYS * 24 * 60 * 60 * 1000;

export function orderMoves(
  order: Pick<
    ViewOrder,
    "status" | "paymentMethod" | "shippedAt" | "deliveredAt"
  >,
  now = Date.now(),
) {
  const { status } = order;
  return {
    ship:
      status === OrderStatus.PAID ||
      (status === OrderStatus.PENDING &&
        order.paymentMethod === PaymentMethod.COD),
    cancel:
      status === OrderStatus.PENDING ||
      status === OrderStatus.PAID ||
      (status === OrderStatus.SHIPPED &&
        !order.deliveredAt &&
        now - Date.parse(order.shippedAt) > HANGS_AFTER_MS),
  };
}

export function isShipped(status: OrderStatus) {
  return status === OrderStatus.SHIPPED;
}

export function isCancelled(status: OrderStatus) {
  return status === OrderStatus.CANCELLED;
}

export const REJECT_REASONS = [
  ReturnRejectReason.NOT_AS_CLAIMED,
  ReturnRejectReason.GOODS_USED,
  ReturnRejectReason.NOT_ENOUGH_PROOF,
  ReturnRejectReason.SETTLED_WITH_BUYER,
  ReturnRejectReason.OTHER,
];

export const CASH_NOTE_MAX = 500;

export function cashNoteError(note: string): string | undefined {
  const length = note.trim().length;
  if (length === 0) return "Vui lòng nhập ghi chú.";
  return length > CASH_NOTE_MAX
    ? `Ghi chú tối đa ${CASH_NOTE_MAX} ký tự.`
    : undefined;
}

export function returnReasonText(
  undo: Pick<ViewUndo, "kind" | "returnReason">,
): string {
  if (undo.kind === UndoKind.GOODWILL) {
    return labelOf("undoKind", UndoKind[undo.kind]);
  }
  return undo.returnReason === ReturnReason.UNSPECIFIED
    ? ""
    : labelOf("returnReason", ReturnReason[undo.returnReason]);
}

export function returnPaymentText(undo: Pick<ViewUndo, "channel">): string {
  return undo.channel === UndoChannel.SELLER_CASH
    ? "Khi nhận hàng"
    : "Trực tuyến";
}
