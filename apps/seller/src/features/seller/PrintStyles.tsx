/**
 * Print stylesheet of the packing slip: one rule that hides every element that is
 * not the slip, around it or inside it. Plain selectors, no `>` and no quotes
 * (React escapes them in text).
 */
const PRINT_CSS =
  "@media print { body :not(:has([data-testid=packing-slip])):not([data-testid=packing-slip]):not([data-testid=packing-slip] *), [data-print-hidden] { display: none !important; } body { background: white; } }";

export function PrintStyles() {
  return <style>{PRINT_CSS}</style>;
}
