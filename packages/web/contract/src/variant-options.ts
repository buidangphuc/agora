import listed from "../../../../contracts/variant-options/options.json";
import type { VariantOptionGroupId, ViewVariantOption } from "./views/listings";

export interface VariantOptionSet {
  id: string;
  label?: string;
  categories: string[];
  values: { slug: string; label: string }[];
}

export interface VariantOptionGroupList {
  id: VariantOptionGroupId;
  label: string;
  sets: VariantOptionSet[];
}

export const VARIANT_OPTIONS = listed as {
  customTextMaxLength: number;
  groups: VariantOptionGroupList[];
};

const findGroup = (group: string) =>
  VARIANT_OPTIONS.groups.find((g) => g.id === group);

export function optionGroupLabel(group: string): string | undefined {
  return findGroup(group)?.label;
}

export function optionLabel(group: string, slug: string): string | undefined {
  return findGroup(group)
    ?.sets.flatMap((s) => s.values)
    .find((v) => v.slug === slug)?.label;
}

export function isListedOption(group: string, slug: string): boolean {
  return optionLabel(group, slug) !== undefined;
}

export function optionChoices(
  group: string,
  categoryId: string,
): { value: string; label: string }[] {
  const sets = findGroup(group)?.sets ?? [];
  return sets
    .filter((s) => s.categories.includes(categoryId))
    .flatMap((s) =>
      s.values.map((v) => ({
        value: v.slug,
        label: s.label ? `${s.label}: ${v.label}` : v.label,
      })),
    );
}

export function optionText(option: ViewVariantOption): string {
  return option.value
    ? (optionLabel(option.group, option.value) ?? option.value)
    : option.customText.trim();
}

export function variantName(options: ViewVariantOption[]): string {
  return VARIANT_OPTIONS.groups
    .flatMap((g) => options.filter((o) => o.group === g.id))
    .map(optionText)
    .join(" / ");
}
