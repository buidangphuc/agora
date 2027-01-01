import { formatParts } from "@fe-platform/contract/views/money";
import type { ViewUndo } from "@fe-platform/contract/views/undos";

export function amountText(undo: ViewUndo): string {
  if (undo.partsUnknown) return "Chưa tính được";
  if (undo.money === 0 && undo.xu === 0) return "";
  const parts = formatParts(undo.money, undo.xu);
  return undo.estimated ? `${parts} (dự kiến)` : parts;
}
