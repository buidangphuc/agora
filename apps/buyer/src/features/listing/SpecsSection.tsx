import type { ViewVariant } from "@/lib/gateway/listings";
import { VARIANT_OPTIONS } from "@fe-platform/contract/variant-options";
import {
  formatWeight,
  originCountryName,
} from "@fe-platform/contract/views/attributes";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { SelectedOption, SelectedSku, SelectedStock } from "./SelectedSku";

/**
 * "Chi tiết" section (`#specs`, always rendered): a Descriptions specs block from
 * real fields only (category name, selected-variant options, stock and SKU) followed by the
 * description text. A row without data is omitted, never invented.
 */
export function SpecsSection({
  categoryName,
  brandName,
  originCountry = "",
  weightGrams = 0,
  hasSku,
  variants,
  description,
}: {
  categoryName?: string;
  brandName?: string;
  originCountry?: string;
  weightGrams?: number;
  /** Whether any variant carries a SKU (the value itself is the client leaf). */
  hasSku: boolean;
  variants: ViewVariant[];
  description: string;
}) {
  const attributes = [
    { key: "brand", label: "Thương hiệu", children: brandName },
    {
      key: "origin",
      label: "Xuất xứ",
      children: originCountryName(originCountry),
    },
    { key: "weight", label: "Cân nặng", children: formatWeight(weightGrams) },
  ].filter((row) => row.children);
  const items = [
    ...(categoryName
      ? [{ key: "category", label: "Danh mục", children: categoryName }]
      : []),
    ...attributes,
    ...VARIANT_OPTIONS.groups
      .filter((g) =>
        variants.some((v) => v.options.some((o) => o.group === g.id)),
      )
      .map((g) => ({
        key: g.id,
        label: g.label,
        children: <SelectedOption group={g.id} />,
      })),
    { key: "stock", label: "Kho hàng", children: <SelectedStock /> },
    ...(hasSku
      ? [{ key: "sku", label: "Mã SKU", children: <SelectedSku /> }]
      : []),
  ];

  return (
    <section
      id="specs"
      aria-labelledby="specs-heading"
      className="scroll-mt-40"
    >
      <Card padded>
        <div className="space-y-6">
          <h2
            id="specs-heading"
            className="text-xl font-semibold tracking-tight text-text-primary"
          >
            CHI TIẾT SẢN PHẨM
          </h2>
          <Descriptions items={items} column={2} />
          {description.trim() !== "" && (
            <div className="space-y-3 border-t border-border-subtle pt-6">
              <h3 className="text-base font-semibold text-text-primary">
                MÔ TẢ SẢN PHẨM
              </h3>
              <p className="whitespace-pre-line break-words text-base leading-relaxed text-text-secondary">
                {description}
              </p>
            </div>
          )}
        </div>
      </Card>
    </section>
  );
}
