import { fill } from "@fe-platform/contract/views/fill";
import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney } from "@fe-platform/contract/views/money";
import { type ViewUndo, undoFacts } from "@fe-platform/contract/views/undos";

export function splitFacts(undo: ViewUndo) {
  const feeTexts = [
    ...(["SHIPPING", "SHIPPING_OF_TOTAL"] as const).map(
      (name) =>
        fill(labelOf("undoFact", name), {
          shipping: formatMoney(undo.shipping),
          total: formatMoney(undo.money + undo.xu),
        }).text,
    ),
    labelOf("undoFact", "WITHOUT_GOODS_STAFF"),
  ];
  const facts = undoFacts(undo, "staff");
  return {
    fee: facts.filter((fact) => feeTexts.includes(fact)),
    rest: facts.filter((fact) => !feeTexts.includes(fact)),
  };
}
