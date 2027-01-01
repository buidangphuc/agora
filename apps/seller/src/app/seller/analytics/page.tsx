import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";

import { AnalyticsView } from "@/features/seller/AnalyticsView";
import type { ForecastItem } from "@/features/seller/ForecastCard";
import { SellerPageHeader } from "@/features/seller/SellerPageHeader";
import {
  RANGES,
  RANGE_LABEL,
  parseRange,
  rangeWindow,
} from "@/features/seller/domain/analyticsRange";
import {
  getDemandForecast,
  getRevenueBreakdown,
  getSellerFunnel,
  getStockReport,
} from "@/lib/gateway/analytics";
import { type ViewListing, getListings } from "@/lib/gateway/listings";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { Tabs } from "@fe-platform/ui/adapters/Tabs";

export const dynamic = "force-dynamic";

export const metadata = { title: "Báo cáo doanh thu" };

const href = (range: string) => `/seller/analytics?range=${range}`;

/** Dashboard > Analysis: KPI row, funnel Progress rows, revenue Table, ?range Tabs. */
export default async function SellerAnalyticsPage(props: {
  searchParams?: Promise<{ range?: string }>;
}) {
  const searchParams = (await props.searchParams) ?? {};
  const me = getPrincipal();
  if (!me) redirectGuestToLogin("/seller/analytics", searchParams);
  if (!hasScope("listing.write")) return null;

  const range = parseRange(searchParams.range);
  const [funnel, revenue, scoped, stockReport] = await Promise.allSettled([
    getSellerFunnel(me.id, { throwOnError: true }),
    getRevenueBreakdown(me.id, { throwOnError: true }),
    getRevenueBreakdown(me.id, { throwOnError: true, ...rangeWindow(range) }),
    getStockReport(me.id),
  ]);

  const stockRows =
    stockReport.status === "fulfilled" ? stockReport.value.rows : [];
  const pendingNames =
    stockRows.length > 0
      ? getListings(stockRows.map((r) => r.listingId)).catch(
          () => new Map<string, ViewListing>(),
        )
      : new Map<string, ViewListing>();

  let forecastItems: ForecastItem[] | null = null;
  if (scoped.status === "fulfilled") {
    const picks = [...scoped.value.topSkus]
      .filter((t) => t.listingId !== "")
      .sort((a, b) => b.revenue - a.revenue)
      .slice(0, 5);
    const results = await Promise.allSettled(
      picks.map((t) => getDemandForecast(me.id, t.listingId)),
    );
    forecastItems = picks.map((t, i) => ({
      listingId: t.listingId,
      sku: t.sku,
      result: results[i],
    }));
  }

  const names = await pendingNames;
  const stock =
    stockReport.status === "fulfilled"
      ? {
          ...stockReport.value,
          items: stockRows.map((r) => {
            const listing = names.get(r.listingId);
            return {
              ...r,
              title: listing?.title ?? r.listingId,
              variantName:
                listing?.variants.find((v) => v.id === r.variantId)?.name ?? "",
            };
          }),
        }
      : null;

  return (
    <>
      <SellerPageHeader
        title="Báo cáo doanh thu"
        description="Phễu chuyển đổi và doanh thu theo ngày từ dữ liệu thật của shop."
      />
      <Tabs
        activeId={range}
        hrefFor={href}
        items={RANGES.map((r) => ({ id: r, label: RANGE_LABEL[r] }))}
      />
      <AnalyticsView
        funnel={funnel.status === "fulfilled" ? funnel.value : null}
        revenue={revenue.status === "fulfilled" ? revenue.value : null}
        range={range}
        retryHref={href(range)}
        forecastItems={forecastItems}
        stock={stock}
      />
    </>
  );
}
