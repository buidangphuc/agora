export const DEFAULT_CURRENCY = "VND";

export function formatMinor(
  minor: bigint | number | string,
  currency?: string,
) {
  return formatPrice(minor, currency || DEFAULT_CURRENCY);
}

export function formatPrice(minor: bigint | string | number, currency: string) {
  const amount = Number(minor);
  try {
    return new Intl.NumberFormat("en", {
      style: "currency",
      currency: currency || "VND",
      maximumFractionDigits: 0,
    }).format(amount);
  } catch {
    return `${amount} ${currency}`;
  }
}
