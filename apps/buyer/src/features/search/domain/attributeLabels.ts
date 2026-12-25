import {
  optionGroupLabel,
  optionLabel,
} from "@fe-platform/contract/variant-options";

/**
 * Display labels for the dynamic facets. The search answer carries only a facet
 * group and a slug. Colour and size read their labels from the list of variant
 * options. For the classifier groups they are derived here: a Vietnamese title per
 * known group (fallback: the group id) and the slug read back as words.
 */
const GROUP_LABELS: Record<string, string> = {
  connectivity: "Kết nối",
  feature: "Tính năng",
  material: "Chất liệu",
  display: "Màn hình",
  capacity: "Dung lượng",
  ram: "RAM",
  power: "Công suất",
  style: "Kiểu dáng",
  usage: "Nhu cầu sử dụng",
  edition: "Phiên bản",
  general: "Khác",
};

export function attributeGroupLabel(group: string): string {
  return optionGroupLabel(group) ?? GROUP_LABELS[group] ?? group;
}

/** ("color", "xanh-la") -> "Xanh lá"; ("connectivity", "bluetooth-5-3") -> "Bluetooth 5 3". */
export function attributeValueLabel(group: string, slug: string): string {
  const listed = optionLabel(group, slug);
  if (listed) return listed;
  const words = slug.replace(/-/g, " ").trim();
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : slug;
}

/** `sku.color` -> { prefix: "sku", group: "color" }. */
export function splitAttrKey(key: string): { prefix: string; group: string } {
  const dot = key.indexOf(".");
  return { prefix: key.slice(0, dot), group: key.slice(dot + 1) };
}
