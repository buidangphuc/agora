import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import type { ViewVariantOption } from "@fe-platform/contract/views/listings";
import { formatMoney } from "@fe-platform/contract/views/money";
import { OPTION_MESSAGES, variantOptionErrors } from "./variantOptions";

/**
 * Listing field rules shared by the form (blur/submit) and saveListingAction,
 * so the inline message and the server message are the same text.
 */
export type SellField =
  | "title"
  | "price"
  | "stock"
  | "stockDelta"
  | "categoryId"
  | "brandCode"
  | "brandOther"
  | "originCountry"
  | "weightGrams"
  | "variantOptions"
  | "variantPrice"
  | "variantStock"
  | "variantSku";
export type FieldErrors = Partial<Record<SellField, string>>;

export interface ListingFields {
  title: string;
  price: number;
  stock: number;
  stockDelta?: number;
  categoryId: string;
  brandOther?: string;
  brandOtherRequired?: boolean;
  weightGrams?: number;
  variants?: {
    options?: ViewVariantOption[];
    price?: number;
    stock?: number;
    sku?: string;
  }[];
}

const MAX_PRICE = FIELD_LIMITS["listing.price"].max;
export const TITLE_LIMIT = FIELD_LIMITS["listing.title"].max;
export const BRAND_OTHER_LIMIT = FIELD_LIMITS["listing.brand_other"].max;
const MAX_WEIGHT = FIELD_LIMITS["listing.weight"].max;

export const FIELD_MESSAGES: Record<SellField, string> = {
  title: "Tiêu đề bắt buộc.",
  price: "Giá không hợp lệ.",
  stock: "Tồn kho không hợp lệ.",
  stockDelta: "Số điều chỉnh phải là số nguyên.",
  categoryId: "Chọn ngành hàng.",
  brandCode: "Chọn lại thương hiệu.",
  originCountry: "Chọn lại xuất xứ.",
  brandOther: `Tên thương hiệu tối đa ${BRAND_OTHER_LIMIT} ký tự.`,
  weightGrams: `Khối lượng phải là số nguyên từ 1 đến ${MAX_WEIGHT.toLocaleString("vi-VN")} gram.`,
  variantOptions: OPTION_MESSAGES.missing,
  variantPrice: "Giá phân loại không hợp lệ.",
  variantStock: "Tồn kho phân loại phải là số nguyên từ 0 đến 2.147.483.647.",
  variantSku: `SKU chỉ gồm chữ không dấu, số và . _ -, tối đa ${FIELD_LIMITS["listing.sku"].max} ký tự.`,
};
const BRAND_OTHER_MISSING = "Nhập tên thương hiệu.";
const SKU_CHARACTERS = /^[A-Za-z0-9._-]*$/;

export function variantSkuError(sku?: string): string | undefined {
  const typed = (sku ?? "").trim();
  return SKU_CHARACTERS.test(typed) &&
    typed.length <= FIELD_LIMITS["listing.sku"].max
    ? undefined
    : FIELD_MESSAGES.variantSku;
}

export const MAX_STOCK = 2_147_483_647;
const VARIANT_PRICE_OVER_MESSAGE = `Giá phân loại tối đa là ${formatMoney(MAX_PRICE)}.`;
const PRICE_OVER_MESSAGE = `Giá tối đa là ${formatMoney(MAX_PRICE)}.`;
const STOCK_MAX_MESSAGE = "Tồn kho tối đa là 2.147.483.647.";
export const STOCK_OVER_MESSAGE =
  "Tồn kho sau điều chỉnh tối đa là 2.147.483.647.";

export const NEGATIVE_RESULT_MESSAGE = "Tồn kho sau điều chỉnh không được âm.";

export function variantPriceError(price?: number): string | undefined {
  if (price === undefined) return undefined;
  if (!Number.isSafeInteger(price) || price < 0) {
    return FIELD_MESSAGES.variantPrice;
  }
  return price > MAX_PRICE ? VARIANT_PRICE_OVER_MESSAGE : undefined;
}

export function variantStockError(stock?: number): string | undefined {
  if (stock === undefined) return undefined;
  return Number.isInteger(stock) && stock >= 0 && stock <= MAX_STOCK
    ? undefined
    : FIELD_MESSAGES.variantStock;
}

export function listingPriceError(price: number): string | undefined {
  if (!Number.isSafeInteger(price) || price <= 0) return FIELD_MESSAGES.price;
  return price > MAX_PRICE ? PRICE_OVER_MESSAGE : undefined;
}

export function listingStockError(stock: number): string | undefined {
  if (!Number.isInteger(stock) || stock < 0) return FIELD_MESSAGES.stock;
  return stock > MAX_STOCK ? STOCK_MAX_MESSAGE : undefined;
}

/** Errors for the required fields: title, whole price > 0, stock >= 0, category. */
export function validateListingFields(f: ListingFields): FieldErrors {
  const errors: FieldErrors = {};
  if (!f.title.trim()) errors.title = FIELD_MESSAGES.title;
  else if ([...f.title.trim()].length > TITLE_LIMIT) {
    errors.title = `Tiêu đề tối đa ${TITLE_LIMIT} ký tự.`;
  }
  if (f.brandOtherRequired && !(f.brandOther ?? "").trim()) {
    errors.brandOther = BRAND_OTHER_MISSING;
  } else if ([...(f.brandOther ?? "").trim()].length > BRAND_OTHER_LIMIT) {
    errors.brandOther = FIELD_MESSAGES.brandOther;
  }
  if (
    f.weightGrams !== undefined &&
    !(
      Number.isInteger(f.weightGrams) &&
      f.weightGrams >= 1 &&
      f.weightGrams <= MAX_WEIGHT
    )
  ) {
    errors.weightGrams = FIELD_MESSAGES.weightGrams;
  }
  const priceError = listingPriceError(f.price);
  if (priceError) errors.price = priceError;
  const stockError = listingStockError(f.stock);
  if (stockError) errors.stock = stockError;
  if (f.stockDelta !== undefined) {
    if (!Number.isInteger(f.stockDelta)) {
      errors.stockDelta = FIELD_MESSAGES.stockDelta;
    } else if (
      f.stockDelta !== 0 &&
      Number.isFinite(f.stock) &&
      f.stock + f.stockDelta < 0
    ) {
      errors.stockDelta = NEGATIVE_RESULT_MESSAGE;
    } else if (f.stockDelta > 0 && f.stock + f.stockDelta > MAX_STOCK) {
      errors.stockDelta = STOCK_OVER_MESSAGE;
    }
  }
  if (!f.categoryId.trim()) errors.categoryId = FIELD_MESSAGES.categoryId;
  for (const v of f.variants ?? []) {
    const [option] = Object.values(
      variantOptionErrors(v.options, f.categoryId),
    );
    const price = variantPriceError(v.price);
    const stock = variantStockError(v.stock);
    const sku = variantSkuError(v.sku);
    if (sku) errors.variantSku ??= sku;
    if (option) errors.variantOptions ??= option;
    if (price) errors.variantPrice ??= price;
    if (stock) errors.variantStock ??= stock;
  }
  return errors;
}
