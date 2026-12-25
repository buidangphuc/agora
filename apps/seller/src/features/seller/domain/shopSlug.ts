/** Storefront slug is required by listing; derived from the seller id. */
export function defaultSlug(sellerId: string): string {
  return `shop-${sellerId
    .toLowerCase()
    .replace(/[^a-z0-9]/g, "")
    .slice(0, 12)}`;
}
