import { Button, Card, Image, Input, Link } from "@fe-platform/ui";
import { Page } from "../../../components/Page";
import type { ProductView } from "../../../lib/products";

export type ProductsViewProps = {
  query: string;
  products: ProductView[];
  nextHref?: string;
};

export function ProductsView({ query, products, nextHref }: ProductsViewProps) {
  return (
    <Page
      title="Products"
      description={query ? `Results for "${query}"` : undefined}
    >
      <form
        action="/products"
        method="get"
        className="flex flex-col items-stretch gap-3 sm:flex-row sm:items-end"
      >
        <div className="flex-1">
          <Input label="Search products" name="q" defaultValue={query} />
        </div>
        <Button type="submit" variant="secondary">
          Search
        </Button>
      </form>
      {products.length === 0 ? (
        <p className="text-text-secondary">
          {query
            ? "Nothing matches that search."
            : "No products are published yet."}
        </p>
      ) : (
        <ul className="grid grid-cols-1 gap-6 sm:grid-cols-2 lg:grid-cols-3">
          {products.map((p) => (
            <li key={p.id}>
              <Card>
                <div className="flex flex-col gap-4">
                  {p.imageUrl ? (
                    <Image src={p.imageUrl} alt="" aspect="square" />
                  ) : null}
                  <h2 className="text-xl font-semibold">
                    <Link href={`/products/${p.id}`}>{p.title}</Link>
                  </h2>
                  {p.description ? (
                    <p className="text-text-secondary">{p.description}</p>
                  ) : null}
                  <p className="text-xl font-semibold">{p.price}</p>
                </div>
              </Card>
            </li>
          ))}
        </ul>
      )}
      {nextHref ? <Link href={nextHref}>Next page</Link> : null}
    </Page>
  );
}
