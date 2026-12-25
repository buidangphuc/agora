import type { ViewVariantOption } from "@fe-platform/contract/views/listings";

export interface FormVariant {
  id?: string;
  name?: string;
  options?: ViewVariantOption[];
  sku?: string;
  price?: number;
  stock?: number;
}

export interface ListingDefaults {
  id?: string;
  title?: string;
  description?: string;
  price?: number;
  currency?: string;
  status?: string;
  imageKeys?: string[];
  categoryId?: string;
  stock?: number;
  variants?: FormVariant[];
}

export interface CategoryOption {
  id: string;
  name: string;
  iconUrl?: string;
}
