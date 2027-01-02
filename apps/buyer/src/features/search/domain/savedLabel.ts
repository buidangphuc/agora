import { formatMoney } from "@fe-platform/contract/views/money";

import { attributeLabel, splitAttrKey } from "./attributeLabels";
import { savedSearchState } from "./url";

export interface FilterNames {
  categories: Record<string, string>;
  brands: Record<string, string>;
}

function filterParts(query: string, filtersJson: string, names: FilterNames) {
  const state = savedSearchState(query, filtersJson);
  const parts: string[] = [];
  if (state.category) {
    parts.push(names.categories[state.category] ?? "Một danh mục");
  }
  if (state.brand) parts.push(names.brands[state.brand] ?? state.brand);
  if (state.seller) parts.push("Một shop");
  if (state.minPrice && state.maxPrice) {
    parts.push(
      `${formatMoney(state.minPrice)} - ${formatMoney(state.maxPrice)}`,
    );
  } else if (state.minPrice) {
    parts.push(`Từ ${formatMoney(state.minPrice)}`);
  } else if (state.maxPrice) {
    parts.push(`Đến ${formatMoney(state.maxPrice)}`);
  }
  if (state.minRating) parts.push(`Từ ${state.minRating} sao`);
  for (const [key, slugs] of Object.entries(state.attrs)) {
    const { group } = splitAttrKey(key);
    for (const slug of slugs) {
      parts.push(attributeLabel(group, { key: slug }));
    }
  }
  return parts;
}

export function savedSearchLabels(
  saved: { query: string; filtersJson: string }[],
  names: FilterNames,
): { title: string; filters: string; label: string }[] {
  const seen = new Map<string, number>();
  return saved.map((s) => {
    const title = s.query || "(tất cả)";
    const parts = filterParts(s.query, s.filtersJson, names);
    const base = [title, ...parts].join(" · ");
    const nth = (seen.get(base) ?? 0) + 1;
    seen.set(base, nth);
    const again = nth > 1 ? ` (${nth})` : "";
    return {
      title,
      filters: `${parts.join(" · ")}${again}`.trim(),
      label: `${base}${again}`,
    };
  });
}
