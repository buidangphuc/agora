import {
  listingPriceError,
  listingStockError,
  variantPriceError,
  variantStockError,
} from "@/features/listing/domain/validation";
import type { ViewListing } from "@/lib/gateway/listings";
import type {
  OfferChange,
  OfferResultView,
} from "@/lib/gateway/listings-offers";
import { formatMoney } from "@fe-platform/contract/views/money";
import { isListingLocked } from "./listingStatus";

/** The most updates `BatchUpdateOffers` takes. */
export const MAX_OFFER_CHANGES = 50;

export const NO_ANSWER_MESSAGE =
  "Chưa nhận được kết quả. Bấm Gửi lại để kiểm tra, thay đổi không bị tính hai lần.";

export interface OfferRow {
  key: string;
  listing: ViewListing;
  variantId: string;
  /** Unique on the page: the product title, with the variant name behind it. */
  name: string;
  price: number;
  stock: number;
  locked: boolean;
}

export interface OfferDraft {
  price?: string;
  stock?: string;
}

export const offerKey = (listingId: string, variantId: string) =>
  `${listingId}:${variantId}`;

export function offerRows(items: ViewListing[]): OfferRow[] {
  return items.flatMap((listing) => {
    const locked = isListingLocked(listing);
    const row = (
      variantId: string,
      name: string,
      { price, stock }: { price: number; stock: number },
    ) => ({
      key: offerKey(listing.id, variantId),
      listing,
      variantId,
      name,
      price,
      stock,
      locked,
    });
    return [
      row("", listing.title, listing),
      ...listing.variants.map((v) =>
        row(v.id, `${listing.title} - ${v.name}`, v),
      ),
    ];
  });
}

const toNumber = (text: string) =>
  text.trim() === "" ? Number.NaN : Number(text);

export function readDraft(
  row: OfferRow,
  draft: OfferDraft = {},
): { change?: OfferChange; priceError?: string; stockError?: string } {
  const price = draft.price === undefined ? row.price : toNumber(draft.price);
  const stock = draft.stock === undefined ? row.stock : toNumber(draft.stock);
  const priceError =
    price === row.price
      ? undefined
      : (row.variantId ? variantPriceError : listingPriceError)(price);
  const stockError =
    stock === row.stock
      ? undefined
      : (row.variantId ? variantStockError : listingStockError)(stock);
  if (priceError || stockError) return { priceError, stockError };
  if (price === row.price && stock === row.stock) return {};
  return {
    change: {
      listingId: row.listing.id,
      variantId: row.variantId,
      ...(price !== row.price && { price: { price, expected: row.price } }),
      ...(stock !== row.stock && {
        stock: { delta: stock - row.stock, expected: row.stock },
      }),
    },
  };
}

export interface OfferMessage {
  field?: "price" | "stock";
  text: string;
}

export function refusalMessage(r: OfferResultView): OfferMessage | undefined {
  switch (r.status) {
    case "ok":
      return undefined;
    case "conflict":
      return {
        field: "price",
        text: `Giá đã đổi ở nơi khác, hiện là ${formatMoney(r.price)}.`,
      };
    case "stock_below_zero":
      return {
        field: "stock",
        text: `Không đủ kho để giảm, hiện còn ${r.stock}.`,
      };
    case "locked":
      return { text: "Sản phẩm đang bị khóa hoặc tạm ẩn." };
    case "not_found":
      return { text: "Không còn sản phẩm hoặc phân loại này." };
    case "invalid":
      return { text: "Giá trị không hợp lệ." };
    case "not_applied":
      return { text: "Chưa lưu vì một dòng khác của sản phẩm bị từ chối." };
  }
}

export function savedMessage(change: OfferChange, r: OfferResultView): string {
  const expected = change.stock && change.stock.expected + change.stock.delta;
  return expected === undefined || expected === r.stock
    ? "Đã lưu"
    : `Đã lưu, kho hiện có ${r.stock}`;
}
