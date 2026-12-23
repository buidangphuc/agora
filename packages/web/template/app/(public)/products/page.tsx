import { gatewayClients, loadProductPage } from "../../../lib/products";
import { ProductsView } from "./ProductsView";

export const dynamic = "force-dynamic";

export default async function ProductsPage({
  searchParams,
}: {
  searchParams: Promise<{ q?: string | string[]; cursor?: string }>;
}) {
  const sp = await searchParams;
  const q = (Array.isArray(sp.q) ? sp.q[0] : sp.q)?.trim() ?? "";
  const { items: products, nextCursor } = await loadProductPage(
    await gatewayClients(),
    { query: q, cursor: sp.cursor },
  );
  return (
    <ProductsView
      query={q}
      products={products}
      nextHref={
        nextCursor
          ? `/products?${new URLSearchParams({ ...(q ? { q } : {}), cursor: nextCursor })}`
          : undefined
      }
    />
  );
}
