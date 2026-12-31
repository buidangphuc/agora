import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

export const LOW_STOCK_THRESHOLD = 5;

export interface Kpi {
  key: string;
  title: string;
  value: number;
  note?: string;
  tone?: "danger";
}

/**
 * Workplace KPIs, derived from server-side counts. A KPI whose source failed
 * (`null`) is omitted instead of shown as a placeholder zero.
 */
export function deriveWorkplaceKpis(sources: {
  listingsTotal: number | null;
  publishedTotal: number | null;
  firstPageStocks: number[] | null;
  overdueCount: number;
  statusCounts: Partial<Record<OrderStatus, number>> | null;
}): Kpi[] {
  const kpis: Kpi[] = [];
  const {
    listingsTotal,
    publishedTotal,
    firstPageStocks,
    overdueCount,
    statusCounts,
  } = sources;
  if (listingsTotal !== null) {
    kpis.push({ key: "total", title: "Tổng sản phẩm", value: listingsTotal });
  }
  if (publishedTotal !== null) {
    kpis.push({
      key: "published",
      title: labelOf("listingStatus", "PUBLISHED"),
      value: publishedTotal,
    });
  }
  if (firstPageStocks !== null) {
    kpis.push({
      key: "low-stock",
      title: `Sắp hết hàng (≤ ${LOW_STOCK_THRESHOLD})`,
      value: firstPageStocks.filter((stock) => stock <= LOW_STOCK_THRESHOLD)
        .length,
    });
  }
  if (statusCounts) {
    kpis.push({
      key: "to-ship",
      title: "Cần gửi",
      value:
        (statusCounts[OrderStatus.PENDING] ?? 0) +
        (statusCounts[OrderStatus.PAID] ?? 0),
      ...(overdueCount > 0 && {
        note: `Quá hạn: ${overdueCount}`,
        tone: "danger" as const,
      }),
    });
  }
  return kpis;
}
