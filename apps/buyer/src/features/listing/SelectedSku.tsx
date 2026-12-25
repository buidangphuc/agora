"use client";

import { usePurchase } from "@/features/cart/PurchaseContext";
import { optionText } from "@fe-platform/contract/variant-options";

/** SKU of the selected variant (client leaf: follows a selection at once). */
export function SelectedSku() {
  const { selected } = usePurchase();
  return <span data-testid="pdp-sku">{selected.sku || "—"}</span>;
}

/** Stock of the selected variant, as a spec value ("12 sản phẩm"). */
export function SelectedStock() {
  const { selected } = usePurchase();
  return <span data-testid="pdp-spec-stock">{selected.stock} sản phẩm</span>;
}

/** Label or custom text of one option of the selected variant ("Xanh lá"). */
export function SelectedOption({ group }: { group: string }) {
  const { selected } = usePurchase();
  const option = selected.variant?.options.find((o) => o.group === group);
  return (
    <span data-testid={`pdp-option-${group}`}>
      {option ? optionText(option) : "—"}
    </span>
  );
}
