import { Input } from "@fe-platform/ui/adapters/Input";
import { Select } from "@fe-platform/ui/adapters/Select";
import type { CountryOption } from "../domain/countries";
import { BRAND_OTHER_LIMIT } from "../domain/validation";
import { Section } from "./Section";
import type { BrandOption } from "./types";
import { type ListingFormState, OTHER_BRAND } from "./useListingForm";

const withSaved = (
  options: { value: string; label: string }[],
  saved: string,
) =>
  !saved || saved === OTHER_BRAND || options.some((o) => o.value === saved)
    ? options
    : [...options, { value: saved, label: saved }];

export function AttributesSection({
  form,
  brands,
  countries,
}: {
  form: ListingFormState;
  brands: BrandOption[];
  countries: CountryOption[];
}) {
  const {
    brand,
    setBrand,
    brandOther,
    setBrandOther,
    originCountry,
    setOriginCountry,
    weight,
    setWeight,
    errorOf,
    touch,
    change,
  } = form;
  return (
    <Section title="Thuộc tính sản phẩm">
      <div className="grid grid-cols-1 gap-5 sm:grid-cols-2">
        <Select
          label="Thương hiệu"
          id="brand"
          value={brand}
          error={errorOf("brandCode")}
          onChange={(e) => change("brandCode", () => setBrand(e.target.value))}
          options={[
            { value: "", label: "Chưa chọn" },
            ...withSaved(
              brands.map((b) => ({ value: b.code, label: b.name })),
              brand,
            ),
            { value: OTHER_BRAND, label: "Thương hiệu khác (tự ghi)" },
          ]}
        />
        {brand === OTHER_BRAND && (
          <Input
            label="Tên thương hiệu"
            id="brandOtherName"
            value={brandOther}
            error={errorOf("brandOther")}
            helperText={`${[...brandOther].length}/${BRAND_OTHER_LIMIT}`}
            onChange={(e) =>
              change("brandOther", () => setBrandOther(e.target.value))
            }
            onBlur={() => touch("brandOther")}
          />
        )}
        <Select
          label="Xuất xứ"
          id="originCountry"
          name="originCountry"
          value={originCountry}
          error={errorOf("originCountry")}
          onChange={(e) =>
            change("originCountry", () => setOriginCountry(e.target.value))
          }
          options={[
            { value: "", label: "Chưa chọn" },
            ...withSaved(
              countries.map((c) => ({ value: c.code, label: c.name })),
              originCountry,
            ),
          ]}
        />
        <Input
          label="Khối lượng (gram)"
          id="weightGrams"
          name="weightGrams"
          inputMode="numeric"
          value={weight}
          error={errorOf("weightGrams")}
          onChange={(e) =>
            change("weightGrams", () => setWeight(e.target.value))
          }
          onBlur={() => touch("weightGrams")}
        />
      </div>
    </Section>
  );
}
