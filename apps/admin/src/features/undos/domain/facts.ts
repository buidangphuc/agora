import { fill } from "@fe-platform/contract/views/fill";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney } from "@fe-platform/contract/views/money";
import { type ViewUndo, undoFacts } from "@fe-platform/contract/views/undos";

export function splitFacts(undo: ViewUndo) {
  const feeTexts = [
    fill(labelOf("undoFact", "SHIPPING"), {
      shipping: formatMoney(undo.shipping),
    }).text,
    labelOf("undoFact", "WITHOUT_GOODS_STAFF"),
  ];
  const facts = undoFacts(undo, "staff");
  return {
    fee: facts.filter((fact) => feeTexts.includes(fact)),
    rest: facts.filter((fact) => !feeTexts.includes(fact)),
  };
}
