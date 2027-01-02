import type { ViewVariantOption } from "@fe-platform/contract/views/listings";

export interface FormVariant {
  id?: string;
  name?: string;
  options?: ViewVariantOption[];
  sku?: string;
  price?: number;
  stock?: number;
}

export interface BrandOption {
  code: string;
  name: string;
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
  brandCode?: string;
  brandOther?: string;
  originCountry?: string;
  weightGrams?: number;
  stock?: number;
  variants?: FormVariant[];
}

export interface CategoryOption {
  id: string;
  name: string;
  iconUrl?: string;
}
