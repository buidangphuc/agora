import type { ViewUndo } from "@fe-platform/contract/views/undos";

import { amountText } from "./domain/amount";
import { splitFacts } from "./domain/facts";

export function AmountCell({ undo }: { undo: ViewUndo }) {
  return (
    <div className="flex flex-col items-end gap-1">
      <span>{amountText(undo)}</span>
      {splitFacts(undo).fee.map((fact) => (
        <span key={fact} className="text-text-secondary">
          {fact}
        </span>
      ))}
    </div>
  );
}
