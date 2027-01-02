import { LinkButton } from "@/features/seller/LinkButton";
import { ProductList } from "@/features/seller/ProductList";
import {
  type SearchParams,
  parseListParams,
} from "@/features/seller/domain/listParams";
import {
  LISTING_STATUSES,
  listingStatusView,
} from "@/features/seller/domain/listingStatus";
import { LISTINGS_PAGE_SIZE } from "@/features/seller/listingsPage";
import { PRODUCTS_HREF } from "@/features/seller/nav";
import { listMyListings } from "@/lib/gateway/listings";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const dynamic = "force-dynamic";

export const metadata = { title: "Tất cả sản phẩm" };

export default async function ProductsPage(props: {
  searchParams?: Promise<SearchParams>;
}) {
  const searchParams = await props.searchParams;
  const principal = getPrincipal();
  if (!principal) redirectGuestToLogin(PRODUCTS_HREF, searchParams);
  if (!hasScope("listing.write")) return null;

  const params = parseListParams(searchParams, LISTING_STATUSES);
  const selected = listingStatusView(params.status);
  const listings = await listMyListings({
    cursor: params.cursor,
    pageSize: LISTINGS_PAGE_SIZE,
    statuses: selected ? [selected.status] : [],
    query: params.q,
  }).catch(() => null);

  return (
    <>
      <PageHeader
        app="work"
        title="Tất cả sản phẩm"
        description="Quản lý giá bán, tồn kho và trạng thái hiển thị."
        actions={
          <LinkButton href="/seller/new" variant="primary">
            Thêm sản phẩm
          </LinkButton>
        }
      />
      <ProductList listings={listings} params={params} />
    </>
  );
}
