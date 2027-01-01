/**
 * Server-only gateway module for analytics (AnalyticsQueryService),
 * reached — like every other domain — ONLY through the gateway (ARCHITECTURE
 * Rule 1). A per-request client is built from the caller's httpOnly `session`
 * cookie, mirroring promotion.ts / notification.ts. No business logic lives
 * here: this module just forwards and maps proto → plain view types.
 */
import "server-only";

import { Timestamp } from "@bufbuild/protobuf";
import { createPromiseClient } from "@connectrpc/connect";

import { AnalyticsQueryService } from "@fe-platform/contract/platform/analytics/v1/analytics_connect";

import { gatewayTransport } from "@fe-platform/gateway-server";
import { getToken } from "./session.js";

function analytics() {
  const transport = gatewayTransport({ token: getToken() });
  return createPromiseClient(AnalyticsQueryService, transport);
}

export interface ViewSellerFunnel {
  impressions: number;
  views: number;
  adds: number;
  orders: number;
}

export interface ViewDayRevenue {
  day: string;
  revenue: number;
  orderCount: number;
}

export interface ViewTopSku {
  sku: string;
  listingId: string;
  revenue: number;
  unitsSold: number;
}

export interface ViewRevenueBreakdown {
  days: ViewDayRevenue[];
  topSkus: ViewTopSku[];
}

/** `throwOnError` surfaces a failed call instead of returning zeros. */
export async function getSellerFunnel(
  sellerId: string,
  opts: { throwOnError?: boolean } = {},
): Promise<ViewSellerFunnel> {
  try {
    const res = await analytics().getSellerFunnel({ sellerId });
    return {
      impressions: Number(res.impressions),
      views: Number(res.views),
      adds: Number(res.adds),
      orders: Number(res.orders),
    };
  } catch (err) {
    if (opts.throwOnError) throw err;
    return { impressions: 0, views: 0, adds: 0, orders: 0 };
  }
}

export async function getRevenueBreakdown(
  sellerId: string,
  opts: { throwOnError?: boolean; from?: Date; to?: Date } = {},
): Promise<ViewRevenueBreakdown> {
  try {
    const res = await analytics().getRevenueBreakdown({
      sellerId,
      ...(opts.from ? { from: Timestamp.fromDate(opts.from) } : {}),
      ...(opts.to ? { to: Timestamp.fromDate(opts.to) } : {}),
    });
    return {
      days: res.days.map((d) => ({
        day: d.day,
        revenue: Number(d.revenue),
        orderCount: Number(d.orderCount),
      })),
      topSkus: res.topSkus.map((t) => ({
        sku: t.sku,
        listingId: t.listingId,
        revenue: Number(t.revenue),
        unitsSold: Number(t.unitsSold),
      })),
    };
  } catch (err) {
    if (opts.throwOnError) throw err;
    return { days: [], topSkus: [] };
  }
}

export interface ViewForecastPoint {
  date: string;
  p10: number;
  p50: number;
  p90: number;
}

export interface ViewDemandForecast {
  sellerId: string;
  listingId: string;
  dailyForecasts: ViewForecastPoint[];
  suggestedReorderPoint: number;
  safetyStock: number;
  modelVersion: string;
  isColdStart: boolean;
  generatedAt: string | null;
}

const FORECAST_HORIZON_DAYS = 14;

/** Always throws on failure: a forecast is never replaced by zeros. */
export async function getDemandForecast(
  sellerId: string,
  listingId: string,
): Promise<ViewDemandForecast> {
  const res = await analytics().getDemandForecast({
    sellerId,
    listingId,
    horizonDays: FORECAST_HORIZON_DAYS,
  });
  return {
    sellerId: res.sellerId,
    listingId: res.listingId,
    dailyForecasts: res.dailyForecasts.map((d) => ({
      date: d.date,
      p10: d.p10,
      p50: d.p50,
      p90: d.p90,
    })),
    suggestedReorderPoint: res.suggestedReorderPoint,
    safetyStock: res.safetyStock,
    modelVersion: res.modelVersion,
    isColdStart: res.isColdStart,
    generatedAt: res.generatedAt
      ? new Date(
          Number(res.generatedAt.seconds) * 1000 +
            Math.floor(res.generatedAt.nanos / 1e6),
        ).toISOString()
      : null,
  };
}

export interface ViewStockRow {
  listingId: string;
  variantId: string;
  stock: number;
  outOfStockSince: string | null;
  outOfStockHours: number;
  knownSince: string;
}

export interface ViewStockReport {
  rows: ViewStockRow[];
  unitCount: number;
  outOfStockCount: number;
}

/** Always throws on failure: stock is never replaced by zeros. */
export async function getStockReport(
  sellerId: string,
): Promise<ViewStockReport> {
  const res = await analytics().getStockReport({ sellerId });
  return {
    rows: res.rows.map((r) => ({
      listingId: r.listingId,
      variantId: r.variantId,
      stock: r.stock,
      outOfStockSince: r.outOfStockSince?.toDate().toISOString() ?? null,
      outOfStockHours:
        (Number(r.outOfStockTime?.seconds ?? 0) +
          (r.outOfStockTime?.nanos ?? 0) / 1e9) /
        3600,
      knownSince: r.knownSince?.toDate().toISOString() ?? "",
    })),
    unitCount: res.unitCount,
    outOfStockCount: res.outOfStockCount,
  };
}
