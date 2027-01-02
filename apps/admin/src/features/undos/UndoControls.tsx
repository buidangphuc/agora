import { UndoAction } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { type ViewUndo, isKnownStage } from "@fe-platform/contract/views/undos";

import { CloseCashControl } from "@/features/orders/CloseCashControl";

import { ApproveControl } from "./ApproveControl";
import { CloseHoldControl } from "./CloseHoldControl";
import { RefundNowControl } from "./RefundNowControl";
import { RejectReturnControl } from "./RejectReturnControl";
import { RetryBookingControl } from "./RetryBookingControl";

export interface UndoRights {
  canDecide: boolean;
  canRetry: boolean;
  canCloseHold: boolean;
}

const OFFERED = [
  UndoAction.APPROVE,
  UndoAction.REJECT,
  UndoAction.REFUND_NOW,
  UndoAction.CLOSE_CASH,
  UndoAction.RETRY_BOOKING,
  UndoAction.CLOSE_DISPUTE_HOLD,
];

function allowed(action: UndoAction, rights: UndoRights) {
  switch (action) {
    case UndoAction.RETRY_BOOKING:
      return rights.canRetry;
    case UndoAction.CLOSE_DISPUTE_HOLD:
      return rights.canCloseHold;
    default:
      return rights.canDecide;
  }
}

export function offeredActions(undo: ViewUndo, rights: UndoRights) {
  if (!isKnownStage(undo.stage)) return [];
  return OFFERED.filter(
    (action) => undo.actions.includes(action) && allowed(action, rights),
  );
}

export function UndoControls({
  undo,
  actions,
}: {
  undo: ViewUndo;
  actions: UndoAction[];
}) {
  return (
    <div className="flex flex-wrap gap-2">
      {actions.map((action) => {
        const label = labelOf("undoAction", UndoAction[action]);
        switch (action) {
          case UndoAction.APPROVE:
            return (
              <ApproveControl
                key={action}
                orderId={undo.orderId}
                returnId={undo.returnId}
                label={label}
              />
            );
          case UndoAction.REJECT:
            return (
              <RejectReturnControl
                key={action}
                returnId={undo.returnId}
                label={label}
              />
            );
          case UndoAction.REFUND_NOW:
            return (
              <RefundNowControl
                key={action}
                orderId={undo.orderId}
                returnId={undo.returnId}
                label={label}
              />
            );
          case UndoAction.CLOSE_CASH:
            return <CloseCashControl key={action} returnId={undo.returnId} />;
          case UndoAction.CLOSE_DISPUTE_HOLD:
            return (
              <CloseHoldControl
                key={action}
                orderId={undo.orderId}
                returnId={undo.returnId}
                label={label}
              />
            );
          case UndoAction.RETRY_BOOKING:
            return (
              <RetryBookingControl
                key={action}
                undoId={undo.undoId}
                label={label}
              />
            );
          default:
            return null;
        }
      })}
    </div>
  );
}
