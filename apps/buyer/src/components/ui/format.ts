export { formatPrice } from "@fe-platform/ui";

const xuFormatter = new Intl.NumberFormat("vi-VN", {
  maximumFractionDigits: 0,
});

export function formatXu(amount: number): string {
  return `${xuFormatter.format(amount)} xu`;
}
