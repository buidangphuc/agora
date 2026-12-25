import {
  optionGroupLabel,
  optionLabel,
} from "@fe-platform/contract/variant-options";

import type { ViewAttributeFacet, ViewFacets } from "@/lib/gateway/search";

export const GROUP_LABELS: ReadonlyMap<string, string> = new Map([
  ["connectivity", "Kết nối"],
  ["feature", "Tính năng"],
  ["material", "Chất liệu"],
  ["display", "Màn hình"],
  ["capacity", "Dung lượng"],
  ["ram", "RAM"],
  ["power", "Công suất"],
  ["style", "Kiểu dáng"],
  ["usage", "Nhu cầu sử dụng"],
  ["edition", "Phiên bản"],
  ["general", "Khác"],
]);

export function attributeGroupLabel(group: string): string {
  return optionGroupLabel(group) ?? GROUP_LABELS.get(group) ?? group;
}

function slugWords(slug: string): string {
  const words = slug.replace(/-/g, " ").trim();
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : slug;
}

export function attributeLabel(
  group: string,
  bucket: { key: string; label?: string },
): string {
  return (
    optionLabel(group, bucket.key) || bucket.label || slugWords(bucket.key)
  );
}

export function selectedAttributeLabel(
  facets: ViewFacets,
  key: string,
  slug: string,
): string {
  const { prefix, group } = splitAttrKey(key);
  const groups: ViewAttributeFacet[] =
    prefix === "sku" ? facets.skus : facets.tags;
  const bucket = groups
    .find((g) => g.group === group)
    ?.buckets.find((b) => b.key === slug);
  return attributeLabel(group, bucket ?? { key: slug });
}

/** `sku.color` -> { prefix: "sku", group: "color" }. */
export function splitAttrKey(key: string): { prefix: string; group: string } {
  const dot = key.indexOf(".");
  return { prefix: key.slice(0, dot), group: key.slice(dot + 1) };
}
