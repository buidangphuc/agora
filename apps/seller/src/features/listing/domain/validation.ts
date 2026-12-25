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
  | "variantPrice";
export type FieldErrors = Partial<Record<SellField, string>>;

export interface ListingFields {
  title: string;
  price: number;
  stock: number;
  stockDelta?: number;
  categoryId: string;
  variants?: { price?: number }[];
}

export const FIELD_MESSAGES: Record<SellField, string> = {
  title: "Tiêu đề bắt buộc.",
  price: "Giá không hợp lệ.",
  stock: "Tồn kho không hợp lệ.",
  stockDelta: "Số điều chỉnh phải là số nguyên.",
  categoryId: "Chọn ngành hàng.",
  variantPrice: "Giá phân loại không hợp lệ.",
};

export const NEGATIVE_RESULT_MESSAGE = "Tồn kho sau điều chỉnh không được âm.";

export function variantPriceError(price?: number): string | undefined {
  if (price === undefined || (Number.isSafeInteger(price) && price >= 0)) {
    return undefined;
  }
  return FIELD_MESSAGES.variantPrice;
}

/** Errors for the required fields: title, whole price > 0, stock >= 0, category. */
export function validateListingFields(f: ListingFields): FieldErrors {
  const errors: FieldErrors = {};
  if (!f.title.trim()) errors.title = FIELD_MESSAGES.title;
  if (!Number.isSafeInteger(f.price) || f.price <= 0) {
    errors.price = FIELD_MESSAGES.price;
  }
  if (!Number.isFinite(f.stock) || f.stock < 0) {
    errors.stock = FIELD_MESSAGES.stock;
  }
  if (f.stockDelta !== undefined) {
    if (!Number.isInteger(f.stockDelta)) {
      errors.stockDelta = FIELD_MESSAGES.stockDelta;
    } else if (
      f.stockDelta !== 0 &&
      Number.isFinite(f.stock) &&
      f.stock + f.stockDelta < 0
    ) {
      errors.stockDelta = NEGATIVE_RESULT_MESSAGE;
    }
  }
  if (!f.categoryId.trim()) errors.categoryId = FIELD_MESSAGES.categoryId;
  if (f.variants?.some((v) => variantPriceError(v.price))) {
    errors.variantPrice = FIELD_MESSAGES.variantPrice;
  }
  return errors;
}
