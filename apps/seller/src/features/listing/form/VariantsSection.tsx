import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { variantName } from "@fe-platform/contract/variant-options";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { MoneyField } from "@fe-platform/ui/adapters/MoneyField";
import { VariantOptionFields } from "../VariantOptionFields";
import {
  variantPriceError,
  variantSkuError,
  variantStockError,
} from "../domain/validation";
import { variantOptionErrors } from "../domain/variantOptions";
import { Section } from "./Section";
import { holdsInput, isSent } from "./rows";
import type { ListingFormState } from "./useListingForm";

export function VariantsSection({ form }: { form: ListingFormState }) {
  const {
    isEdit,
    categoryId,
    rows,
    setRows,
    newRowKey,
    patchVariant,
    variantDeltas,
    setVariantDeltas,
    variantDeltaTouched,
    setVariantDeltaTouched,
    variantDeltaErrors,
    touched,
    touch,
    change,
    edited,
    state,
  } = form;
  const refusedSku = (sku: string) =>
    !edited.variantSku && sku !== "" && sku === state.sku
      ? state.fieldErrors?.variantSku
      : undefined;
  return (
    <Section
      title="Phân loại"
      description="Tùy chọn: chọn màu sắc, kích cỡ theo ngành hàng, với giá và tồn kho riêng."
    >
      {rows.map(({ key, value: v, picked }) => (
        <div
          key={key}
          className="grid grid-cols-1 gap-4 rounded-2xl border border-border-subtle bg-surface-muted p-4 sm:grid-cols-2 xl:grid-cols-4"
        >
          <VariantOptionFields
            options={v.options ?? []}
            categoryId={categoryId}
            errors={
              touched.variantOptions && isSent({ key, value: v, picked })
                ? variantOptionErrors(v.options, categoryId)
                : undefined
            }
            onBlur={() => touch("variantOptions")}
            onChange={(options) => patchVariant(key, { options })}
          />
          <Input
            label="SKU"
            maxLength={FIELD_LIMITS["listing.sku"].max}
            value={v.sku ?? ""}
            error={
              (touched.variantSku ? variantSkuError(v.sku) : undefined) ??
              refusedSku(v.sku?.trim() ?? "")
            }
            onBlur={() => touch("variantSku")}
            onChange={(e) =>
              change("variantSku", () =>
                patchVariant(key, { sku: e.target.value }),
              )
            }
          />
          <MoneyField
            label="Giá (đ)"
            error={
              touched.variantPrice && isSent({ key, value: v, picked })
                ? variantPriceError(v.price)
                : undefined
            }
            onBlur={() => touch("variantPrice")}
            value={v.price ?? null}
            onValueChange={(next) =>
              patchVariant(key, { price: next ?? undefined })
            }
          />
          {isEdit && v.id ? (
            <div className="space-y-2">
              <p className="text-sm text-text-secondary">
                Kho hiện tại: <strong>{v.stock ?? 0}</strong>
              </p>
              <Input
                label={`Điều chỉnh tồn kho (${variantName(v.options ?? []) || v.name})`}
                type="number"
                step={1}
                error={
                  variantDeltaTouched ? variantDeltaErrors[key] : undefined
                }
                value={variantDeltas[key] ?? ""}
                onChange={(e) =>
                  setVariantDeltas((prev) => ({
                    ...prev,
                    [key]: e.target.value,
                  }))
                }
                onBlur={() => setVariantDeltaTouched(true)}
                placeholder="VD: 5 hoặc -2"
              />
            </div>
          ) : (
            <Input
              label="Kho"
              type="number"
              min={0}
              error={
                touched.variantStock && isSent({ key, value: v, picked })
                  ? variantStockError(v.stock)
                  : undefined
              }
              onBlur={() => touch("variantStock")}
              value={v.stock ?? ""}
              onChange={(e) =>
                patchVariant(key, {
                  stock:
                    e.target.value === "" ? undefined : Number(e.target.value),
                })
              }
            />
          )}
          {!isSent({ key, value: v, picked }) &&
            holdsInput({ key, value: v }) && (
              <p className="text-sm text-text-warning sm:col-span-2 xl:col-span-4">
                Chưa chọn tùy chọn nên phân loại này sẽ không được lưu.
              </p>
            )}
          <div className="flex items-end sm:col-span-2 xl:col-span-4 xl:justify-end">
            <Button
              variant="danger"
              size="sm"
              onClick={() => setRows(rows.filter((r) => r.key !== key))}
            >
              Xóa phân loại
            </Button>
          </div>
        </div>
      ))}
      <Button
        variant="outline"
        size="sm"
        fullWidth="mobile"
        onClick={() =>
          setRows([...rows, { key: newRowKey(), value: { options: [] } }])
        }
      >
        Thêm phân loại
      </Button>
    </Section>
  );
}
