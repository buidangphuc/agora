/** The only place the fallback label is built. */
export function shopLabel(
  sellerId: string,
  displayName?: string | null,
): string {
  const name = (displayName ?? "").trim();
  if (name !== "") return name;
  if (sellerId === "") return "Shop";
  return `Shop #${sellerId.slice(0, 6)}`;
}
