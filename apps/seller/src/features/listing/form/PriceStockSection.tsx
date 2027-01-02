import { Input } from "@fe-platform/ui/adapters/Input";
import { MoneyField } from "@fe-platform/ui/adapters/MoneyField";
import { Select } from "@fe-platform/ui/adapters/Select";
import { Section } from "./Section";
import type { ListingFormState } from "./useListingForm";

export function PriceStockSection({ form }: { form: ListingFormState }) {
  const {
    isEdit,
    price,
    setPrice,
    stock,
    setStock,
    stockDelta,
    setStockDelta,
    stockAfter,
    currency,
    setCurrency,
    clientErrors,
    errorOf,
    touch,
    change,
    noteEdit,
  } = form;
  return (
    <Section title="Giá & tồn kho">
      <div className="grid grid-cols-1 gap-5 sm:grid-cols-2 xl:grid-cols-3">
        <MoneyField
          required
          label="Giá bán (đ)"
          error={errorOf("price")}
          id="price"
          name="price"
          value={price === "" ? null : Number(price)}
          onValueChange={(next) => {
            noteEdit("price");
            change("price", () => setPrice(next === null ? "" : String(next)));
          }}
          onBlur={() => touch("price")}
          placeholder="VD: 29.990.000"
        />
        {isEdit ? (
          <div className="space-y-2">
            <p className="text-sm text-text-secondary">
              Kho hiện tại: <strong>{stock}</strong>
            </p>
            <Input
              label="Điều chỉnh tồn kho"
              error={errorOf("stockDelta")}
              id="stockDelta"
              name="stockDelta"
              type="number"
              step={1}
              value={stockDelta}
              onChange={(e) =>
                change("stockDelta", () => setStockDelta(e.target.value))
              }
              onBlur={() => touch("stockDelta")}
              placeholder="VD: 10 hoặc -3"
            />
            {!clientErrors.stockDelta && (
              <p className="text-xs text-text-secondary">
                Tồn kho sau khi lưu: {stockAfter}
              </p>
            )}
          </div>
        ) : (
          <Input
            required
            label="Kho hàng"
            error={errorOf("stock")}
            id="stock"
            name="stock"
            type="number"
            min={0}
            value={stock}
            onChange={(e) => change("stock", () => setStock(e.target.value))}
            onBlur={() => touch("stock")}
            placeholder="VD: 100"
          />
        )}
        <Select
          label="Đơn vị tiền tệ"
          id="currency"
          name="currency"
          value={currency}
          onChange={(e) => setCurrency(e.target.value)}
          options={[{ value: "VND", label: "VND (Việt Nam Đồng)" }]}
        />
      </div>
    </Section>
  );
}
