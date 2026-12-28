export type ShopTheme = "default" | "dark" | "festive";

export interface ShopState {
  shopId: string;
  version: number;
  name: string;
  province: number;
  wardCode: string;
  tagline: string;
  theme: ShopTheme;
  featured: string[];
}

export type ShopDraft = ShopState & { bannerKey?: string };

export interface ShopOpening {
  name: string;
  province: number;
  wardCode: string;
}

export const PROVINCE_MISSING = "Chọn tỉnh / thành phố.";
export const WARD_MISSING = "Chọn phường / xã.";

export function placeErrors(place: {
  province: number;
  wardCode: string;
}): { province?: string; wardCode?: string } {
  return {
    ...(!place.province && { province: PROVINCE_MISSING }),
    ...(!place.wardCode && { wardCode: WARD_MISSING }),
  };
}
