import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import {
  type ViewUndo,
  undoBadge,
  undoSentence,
} from "@fe-platform/contract/views/undos";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { toneOf } from "@fe-platform/ui/adapters/UndoCard";

import { splitFacts } from "./domain/facts";

export function UndoStatus({ undo }: { undo: ViewUndo }) {
  return (
    <div className="flex flex-col items-start gap-1">
      <Tag color={toneOf(undo.stage, "staff")} data-testid="undo-badge">
        {undoBadge(undo.stage, "vi", "staff")}
      </Tag>
      <span data-testid="undo-sentence">
        {undoSentence(undo, "staff", PaymentMethod.UNSPECIFIED)}
      </span>
      {splitFacts(undo).rest.map((fact) => (
        <span key={fact} className="text-text-secondary">
          {fact}
        </span>
      ))}
    </div>
  );
}
