import { redirect } from "next/navigation";

import { SponsoredSlots } from "@/features/ads/SponsoredSlots";
import { loadSponsored } from "@/features/ads/data";
import { dedupe } from "@/features/ads/domain/dedupe";
import { ListingGrid } from "@/features/listing/ListingGrid";
import { EMPTY_FACETS } from "@/lib/gateway/search";
import { batchGetShops, shopLabel } from "@/lib/gateway/shops";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { ActiveFilters } from "./ActiveFilters";
import { CompactPagination } from "./CompactPagination";
import { FilterSidebar } from "./FilterSidebar";
import { SortBar } from "./SortBar";
import { loadBrands, loadCategories, loadSearch, searchKey } from "./data";
import { type SearchState, buildSearchHref } from "./domain/url";

/** "Tìm thấy N sản phẩm" under the page title. Renders nothing on failure. */
export async function ResultCount({ state }: { state: SearchState }) {
  const load = await loadSearch(searchKey(state));
  if (!load.ok) return null;
  return (
    <p className="text-sm text-text-secondary">
      Tìm thấy{" "}
      <strong className="font-semibold text-text-primary">
        {load.result.total}
      </strong>{" "}
      sản phẩm
    </p>
  );
}

/** Filter column. A failed search still shows the (empty) filters, never a crash. */
export async function FilterPanel({ state }: { state: SearchState }) {
  const [load, categories] = await Promise.all([
    loadSearch(searchKey(state)),
    loadCategories(),
  ]);
  const facets = load.ok ? load.result.facets : EMPTY_FACETS;

  const ids = facets.sellers.map((b) => b.key);
  if (state.seller && !ids.includes(state.seller)) ids.push(state.seller);
  const shops = await batchGetShops(ids);
  const brandNames = Object.fromEntries(
    (await loadBrands()).map((b) => [b.code, b.name]),
  );
  const sellerNames = Object.fromEntries(
    ids.map((id) => [id, shopLabel(id, shops.get(id)?.name)]),
  );

  return (
    <FilterSidebar
      facets={facets}
      categories={categories}
      currentCategory={state.category}
      currentSeller={state.seller}
      currentMinPrice={state.minPrice}
      currentMaxPrice={state.maxPrice}
      currentMinRating={state.minRating}
      currentAttrs={state.attrs}
      currentQuery={state.q}
      currentSort={state.sort}
      sellerNames={sellerNames}
      currentBrand={state.brand}
      brandNames={brandNames}
    />
  );
}

/**
 * Results column: sort, active filters, the grid (`data-testid="search-results"`)
 * and pagination. A page past the end redirects to the last page; a backend
 * failure is an error Alert with a retry link, never "no results".
 */
export async function SearchResultsBlock({ state }: { state: SearchState }) {
  const [load, categories] = await Promise.all([
    loadSearch(searchKey(state)),
    loadCategories(),
  ]);
  const categoryName = categories.find((c) => c.id === state.category)?.name;
  const sellerName = state.seller
    ? shopLabel(
        state.seller,
        (await batchGetShops([state.seller])).get(state.seller)?.name,
      )
    : undefined;
  const brandName = state.brand
    ? (await loadBrands()).find((b) => b.code === state.brand)?.name
    : undefined;

  const filters = (
    <ActiveFilters
      state={state}
      facets={load.ok ? load.result.facets : EMPTY_FACETS}
      categoryName={categoryName}
      sellerName={sellerName}
      brandName={brandName}
    />
  );

  if (!load.ok) {
    return (
      <div className="space-y-4">
        {filters}
        <Alert
          type="error"
          title="Không tải được kết quả tìm kiếm"
          description="Hệ thống tìm kiếm tạm thời không phản hồi. Vui lòng thử lại."
          action={
            <Link
              href={buildSearchHref(state, { page: state.page })}
              variant="secondary"
              size="sm"
            >
              Thử lại
            </Link>
          }
        />
      </div>
    );
  }

  const { result } = load;
  if (result.page !== state.page) {
    redirect(buildSearchHref(state, { page: result.page }));
  }

  const hrefFor = (page: number) => buildSearchHref(state, { page });

  const sponsored =
    result.page === 1 && result.items.length > 0
      ? await loadSponsored("search", state.category ?? "")
      : [];
  const organic = dedupe(result.items, sponsored);

  return (
    <div className="space-y-6">
      <SortBar
        currentSort={state.sort}
        totalResults={result.total}
        state={state}
      />
      {filters}

      <SponsoredSlots items={sponsored} />

      <div data-testid="search-results">
        {result.items.length === 0 ? (
          <Card padded>
            <Empty
              description={
                <>
                  <span className="block text-base font-semibold text-text-primary">
                    Không tìm thấy sản phẩm
                  </span>
                  <span className="mt-2 block text-sm">
                    Hãy thử từ khóa khác hoặc bỏ bớt bộ lọc.
                  </span>
                </>
              }
              action={
                <Link href="/search" variant="primary" size="md">
                  Xóa bộ lọc
                </Link>
              }
            />
          </Card>
        ) : (
          <ListingGrid
            listings={organic}
            placementId="search_results"
            impressionId={result.requestId || undefined}
            modelVersion={result.modelVersion}
            query={state.q}
          />
        )}
      </div>

      <div className="hidden justify-center pt-2 sm:flex">
        <Pagination
          current={result.page}
          total={result.total}
          pageSize={result.pageSize}
          hrefFor={hrefFor}
        />
      </div>
      <CompactPagination
        current={result.page}
        total={result.total}
        pageSize={result.pageSize}
        hrefFor={hrefFor}
        className="pt-2 sm:hidden"
      />
    </div>
  );
}
