import { formatMoney } from "@fe-platform/contract/views/money";
import {
  type ViewUndo,
  lineText,
  undoTitle,
} from "@fe-platform/contract/views/undos";

export function ClaimCell({ undo }: { undo: ViewUndo }) {
  return (
    <div className="flex flex-col items-start gap-1">
      <span>{undoTitle(undo)}</span>
      {undo.lines.map((line) => (
        <span key={line.orderItemId} className="break-words">
          {lineText(line)}
          {undo.undoId && `: ${formatMoney(line.goodsValue)}`}
        </span>
      ))}
    </div>
  );
}
