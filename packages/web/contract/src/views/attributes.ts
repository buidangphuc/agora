import { DEFAULT_LANGUAGE, type Language } from "./labels";

export function originCountryName(
  code: string,
  language: Language = DEFAULT_LANGUAGE,
): string {
  if (!/^[A-Z]{2}$/.test(code)) return "";
  return new Intl.DisplayNames([language], { type: "region" }).of(code) ?? "";
}

export function formatWeight(
  grams: number,
  language: Language = DEFAULT_LANGUAGE,
): string {
  if (!Number.isFinite(grams) || grams <= 0) return "";
  const format = new Intl.NumberFormat(language, { maximumFractionDigits: 2 });
  return grams < 1000
    ? `${format.format(grams)} g`
    : `${format.format(grams / 1000)} kg`;
}
