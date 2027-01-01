import { UndoStage } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  type ViewUndo,
  undoBadge,
  undoFacts,
  undoSentence,
} from "@fe-platform/contract/views/undos";
import { Tag } from "@fe-platform/ui/adapters/Tag";

export function UndoStatus({ undo }: { undo: ViewUndo }) {
  return (
    <div className="flex flex-col items-start gap-1">
      <Tag
        color={undo.stage === UndoStage.MONEY_STUCK ? "danger" : "neutral"}
        data-testid="undo-badge"
      >
        {undoBadge(undo.stage)}
      </Tag>
      <span data-testid="undo-sentence">
        {undoSentence(undo, "staff", PaymentMethod.UNSPECIFIED)}
      </span>
      {undoFacts(undo, "staff").map((fact) => (
        <span key={fact} className="text-text-secondary">
          {fact}
        </span>
      ))}
    </div>
  );
}
