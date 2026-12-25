"use client";

import {
  VARIANT_OPTIONS,
  optionChoices,
} from "@fe-platform/contract/variant-options";
import type {
  VariantOptionGroupId,
  ViewVariantOption,
} from "@fe-platform/contract/views/listings";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";
import type { VariantOptionErrors } from "./domain/variantOptions";

const OTHER = ":other";

export function VariantOptionFields({
  options,
  categoryId,
  errors = {},
  onChange,
  onBlur,
}: {
  options: ViewVariantOption[];
  categoryId: string;
  errors?: VariantOptionErrors;
  onChange: (options: ViewVariantOption[]) => void;
  onBlur: () => void;
}) {
  function set(group: VariantOptionGroupId, option?: ViewVariantOption) {
    onChange(
      VARIANT_OPTIONS.groups.flatMap(({ id }) =>
        id === group ? (option ?? []) : options.filter((o) => o.group === id),
      ),
    );
  }

  return VARIANT_OPTIONS.groups.map(({ id, label }) => {
    const chosen = options.find((o) => o.group === id);
    const isOther = chosen !== undefined && chosen.value === "";
    return (
      <div key={id} className="space-y-3">
        <Select
          label={label}
          value={isOther ? OTHER : (chosen?.value ?? "")}
          error={isOther ? undefined : errors[id]}
          onBlur={onBlur}
          onChange={(e) => {
            const value = e.target.value;
            if (value === "") set(id);
            else
              set(id, {
                group: id,
                value: value === OTHER ? "" : value,
                customText: "",
              });
          }}
          options={[
            { value: "", label: "Không có" },
            ...optionChoices(id, categoryId),
            { value: OTHER, label: "Khác" },
          ]}
        />
        {isOther && (
          <Input
            label={`${label} khác`}
            helperText="Người mua không lọc được theo nội dung này."
            value={chosen.customText}
            error={errors[id]}
            onBlur={onBlur}
            onChange={(e) =>
              set(id, { group: id, value: "", customText: e.target.value })
            }
          />
        )}
      </div>
    );
  });
}
