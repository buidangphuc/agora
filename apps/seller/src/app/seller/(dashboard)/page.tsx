import { GettingStartedCard } from "@/features/seller/GettingStartedCard";
import { KpiRow } from "@/features/seller/KpiRow";
import { LinkButton } from "@/features/seller/LinkButton";
import { ProductList } from "@/features/seller/ProductList";
import { QuickActions } from "@/features/seller/QuickActions";
import { RECENT_ORDERS, RecentOrders } from "@/features/seller/RecentOrders";
import { SellerPageHeader } from "@/features/seller/SellerPageHeader";
import { GettingStartedSkeleton } from "@/features/seller/SellerSkeletons";
import { deriveWorkplaceKpis } from "@/features/seller/domain/kpi";
import {
  type SearchParams,
  buildListHref,
  parseListParams,
} from "@/features/seller/domain/listParams";
import {
  LISTING_STATUSES,
  listingStatusView,
} from "@/features/seller/domain/listingStatus";
import { isOverdue } from "@/features/seller/domain/shipBy";
import { LISTINGS_PAGE_SIZE } from "@/features/seller/listingsPage";
import { listMyListings } from "@/lib/gateway/listings";
import { type ViewOrder, listSellerOrdersPage } from "@/lib/gateway/orders";
import { listMyCampaigns, listMyShopVouchers } from "@/lib/gateway/promotion";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { getOwnShop } from "@/lib/gateway/shop-owner";
import { ListingStatus } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Suspense } from "react";

export const dynamic = "force-dynamic";

const TO_SHIP_ROWS = 100;

async function ownShop(sellerId: string) {
  const lookup = await getOwnShop(sellerId);
  if (lookup.kind === "unavailable") throw new Error("shop unavailable");
  return lookup.kind === "found" ? lookup.shop : null;
}

function settled<T>(r: PromiseSettledResult<T>): T | null {
  return r.status === "fulfilled" ? r.value : null;
}

/** Dashboard > Workplace: KPIs, quick actions, recent orders, product Table List. */
export default async function SellerPage(props: {
  searchParams?: Promise<SearchParams>;
}) {
  const searchParams = await props.searchParams;
  const principal = getPrincipal();
  if (!principal) redirectGuestToLogin("/seller", searchParams);
  if (!hasScope("listing.write")) return null;

  const sellerId = principal?.id ?? "";
  const params = parseListParams(searchParams, LISTING_STATUSES);

  const selected = listingStatusView(params.status);
  const statuses = selected ? [selected.status] : [];
  const [
    pageResult,
    firstPageResult,
    publishedResult,
    ordersResult,
    toShipResult,
  ] = await Promise.allSettled([
    listMyListings({
      cursor: params.cursor,
      pageSize: LISTINGS_PAGE_SIZE,
      statuses,
      query: params.q,
    }),
    listMyListings({ pageSize: LISTINGS_PAGE_SIZE }),
    listMyListings({ pageSize: 1, statuses: [ListingStatus.PUBLISHED] }),
    listSellerOrdersPage({ pageSize: RECENT_ORDERS }),
    listSellerOrdersPage({
      statuses: [OrderStatus.PENDING, OrderStatus.PAID],
      pageSize: TO_SHIP_ROWS,
    }),
  ]);

  const listings = settled(pageResult);
  const firstPage = settled(firstPageResult);
  const orderPage = settled(ordersResult);
  const orders: ViewOrder[] | null = orderPage ? orderPage.orders : null;

  const kpis = deriveWorkplaceKpis({
    listingsTotal: firstPage?.total ?? null,
    publishedTotal: settled(publishedResult)?.total ?? null,
    firstPageStocks: firstPage?.items.map((l) => l.stock) ?? null,
    overdueCount:
      settled(toShipResult)?.orders.filter((o) => isOverdue(o)).length ?? 0,
    statusCounts: orderPage ? orderPage.statusCounts : null,
  });
  const here = buildListHref("/seller", { q: params.q, status: params.status });

  return (
    <>
      <SellerPageHeader
        title="Tổng quan gian hàng"
        description="Theo dõi sản phẩm, đơn hàng và thao tác nhanh của shop."
        action={
          <LinkButton href="/seller/new" variant="primary">
            Thêm sản phẩm
          </LinkButton>
        }
      />

      <Suspense fallback={<GettingStartedSkeleton />}>
        <GettingStartedCard
          sources={{
            shop: () => ownShop(sellerId),
            listings: () => listMyListings({ pageSize: 1 }),
            vouchers: () => listMyShopVouchers({ pageSize: 1 }),
            campaigns: () => listMyCampaigns({ pageSize: 1 }),
          }}
        />
      </Suspense>

      {kpis.length > 0 && (
        <section aria-label="Số liệu tổng quan" className="space-y-3">
          <KpiRow
            cells={kpis.map((k) => ({
              key: k.key,
              title: k.title,
              value: k.value.toLocaleString("vi-VN"),
              note: k.note,
              tone: k.tone,
            }))}
          />
          {firstPage !== null && firstPage.total > firstPage.items.length && (
            <p className="text-xs text-text-secondary">
              "Sắp hết hàng" tính trên {LISTINGS_PAGE_SIZE} sản phẩm đầu tiên.
            </p>
          )}
        </section>
      )}
      {kpis.length === 0 && (
        <Alert
          type="warning"
          description="Không tải được số liệu tổng quan."
          action={
            <LinkButton href={here} size="sm">
              Thử lại
            </LinkButton>
          }
        />
      )}

      <div className="grid gap-6 lg:grid-cols-3 lg:items-start lg:gap-8">
        <div className="min-w-0 lg:col-span-2">
          <RecentOrders orders={orders} retryHref={here} />
        </div>
        <QuickActions />
      </div>
      <ProductList listings={listings} params={params} />
    </>
  );
}
