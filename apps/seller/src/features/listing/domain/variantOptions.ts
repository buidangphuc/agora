import {
  VARIANT_OPTIONS,
  optionChoices,
} from "@fe-platform/contract/variant-options";
import type {
  VariantOptionGroupId,
  ViewVariantOption,
} from "@fe-platform/contract/views/listings";

export type VariantOptionErrors = Partial<Record<VariantOptionGroupId, string>>;

export const OPTION_MESSAGES = {
  missing: "Chọn màu sắc hoặc kích cỡ cho phân loại.",
  customText: "Nhập nội dung cho mục Khác.",
  customTextLength: `Mục Khác tối đa ${VARIANT_OPTIONS.customTextMaxLength} ký tự.`,
  category: "Giá trị này không có trong ngành hàng đã chọn.",
};

const isInCategory = (option: ViewVariantOption, categoryId: string) =>
  optionChoices(option.group, categoryId).some((c) => c.value === option.value);

export function variantOptionErrors(
  options: ViewVariantOption[] | undefined,
  categoryId: string,
): VariantOptionErrors {
  if (!options || options.length === 0) {
    return { color: OPTION_MESSAGES.missing };
  }
  const errors: VariantOptionErrors = {};
  for (const option of options) {
    if (option.value) {
      if (!isInCategory(option, categoryId)) {
        errors[option.group] = OPTION_MESSAGES.category;
      }
      continue;
    }
    const length = [...option.customText.trim()].length;
    if (length === 0) errors[option.group] = OPTION_MESSAGES.customText;
    else if (length > VARIANT_OPTIONS.customTextMaxLength) {
      errors[option.group] = OPTION_MESSAGES.customTextLength;
    }
  }
  return errors;
}

export function optionsOfCategory(
  options: ViewVariantOption[],
  categoryId: string,
): ViewVariantOption[] {
  return options.filter((o) => !o.value || isInCategory(o, categoryId));
}
