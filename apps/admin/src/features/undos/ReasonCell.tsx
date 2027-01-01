import { UndoKind } from "@fe-platform/contract/platform/order/v1/order_pb";
import type { ViewUndo } from "@fe-platform/contract/views/undos";

import { returnReasonText } from "@/features/orders/domain/orderRules";

export function ReasonCell({ undo }: { undo: ViewUndo }) {
  if (undo.kind !== UndoKind.RETURN) return null;
  return (
    <div className="flex flex-col items-start gap-1">
      <span>{returnReasonText(undo)}</span>
      {undo.returnNote ? (
        <span className="break-words text-text-secondary">
          {undo.returnNote}
        </span>
      ) : null}
    </div>
  );
}
