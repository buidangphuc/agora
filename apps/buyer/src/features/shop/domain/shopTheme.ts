export interface ShopTheme {
  key: "default" | "dark" | "festive";
  headerBg: string;
  headerText: string;
  accent: string;
}

export const SHOP_THEMES: Record<ShopTheme["key"], ShopTheme> = {
  default: {
    key: "default",
    headerBg: "bg-action-primary-hover",
    headerText: "text-text-inverse",
    accent: "text-text-link",
  },
  dark: {
    key: "dark",
    headerBg: "bg-text-primary",
    headerText: "text-text-inverse",
    accent: "text-text-primary",
  },
  festive: {
    key: "festive",
    headerBg: "bg-danger-dark",
    headerText: "text-text-inverse",
    accent: "text-danger-dark",
  },
};

export function resolveShopTheme(key: string | null | undefined): ShopTheme {
  if (key && Object.prototype.hasOwnProperty.call(SHOP_THEMES, key)) {
    return SHOP_THEMES[key as ShopTheme["key"]];
  }
  return SHOP_THEMES.default;
}
