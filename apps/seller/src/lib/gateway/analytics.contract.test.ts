import { Duration, Timestamp } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { AnalyticsQueryService } from "@fe-platform/contract/platform/analytics/v1/analytics_connect";
import {
  AbcClass,
  type GetDemandForecastRequest,
  GetDemandForecastResponse,
  type GetRevenueBreakdownRequest,
  GetRevenueBreakdownResponse,
  GetSellerFunnelResponse,
  type GetStockReportRequest,
  GetStockReportResponse,
} from "@fe-platform/contract/platform/analytics/v1/analytics_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import {
  getDemandForecast,
  getRevenueBreakdown,
  getSellerFunnel,
  getStockReport,
} from "./analytics.js";

it("funnel and revenue read generated responses", async () => {
  const ranges: GetRevenueBreakdownRequest[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(AnalyticsQueryService, {
      getSellerFunnel: () =>
        new GetSellerFunnelResponse({
          impressions: 1000n,
          views: 200n,
          adds: 30n,
          orders: 4n,
        }),
      getRevenueBreakdown: (req) => {
        ranges.push(req);
        return new GetRevenueBreakdownResponse({
          days: [
            { day: "2026-10-13", revenue: 3000000000n, orderCount: 2n },
            { day: "2026-10-14", revenue: 150000n, orderCount: 1n },
          ],
          topSkus: [
            {
              sku: "SKU-1",
              listingId: "l1",
              revenue: 2500000000n,
              unitsSold: 5n,
            },
          ],
        });
      },
    });
  });

  await expect(getSellerFunnel("s1")).resolves.toEqual({
    impressions: 1000,
    views: 200,
    adds: 30,
    orders: 4,
  });
  await expect(
    getRevenueBreakdown("s1", {
      from: new Date("2026-10-08T00:00:00.000Z"),
      to: new Date("2026-10-15T00:00:00.000Z"),
    }),
  ).resolves.toEqual({
    days: [
      { day: "2026-10-13", revenue: 3000000000, orderCount: 2 },
      { day: "2026-10-14", revenue: 150000, orderCount: 1 },
    ],
    topSkus: [
      { sku: "SKU-1", listingId: "l1", revenue: 2500000000, unitsSold: 5 },
    ],
  });
  expect(ranges.map((r) => r.toJson())).toEqual([
    {
      sellerId: "s1",
      from: "2026-10-08T00:00:00Z",
      to: "2026-10-15T00:00:00Z",
    },
  ]);
});

it("getDemandForecast reads a generated GetDemandForecastResponse", async () => {
  const requests: GetDemandForecastRequest[] = [];
  const dailyForecasts = Array.from({ length: 14 }, (_, i) => ({
    date: `2026-10-${15 + i}`,
    p10: i + 0.1,
    p50: i + 0.5,
    p90: i + 0.9,
  }));
  wire.transport = createRouterTransport(({ service }) => {
    service(AnalyticsQueryService, {
      getDemandForecast: (req) => {
        requests.push(req);
        return new GetDemandForecastResponse({
          sellerId: "s1",
          listingId: "l1",
          dailyForecasts,
          suggestedReorderPoint: 12.3,
          safetyStock: 3.4,
          modelVersion: "baseline-v1",
          isColdStart: false,
          generatedAt: Timestamp.fromDate(new Date("2026-10-14T05:06:07.089Z")),
        });
      },
    });
  });

  await expect(getDemandForecast("s1", "l1")).resolves.toEqual({
    sellerId: "s1",
    listingId: "l1",
    dailyForecasts,
    suggestedReorderPoint: 12.3,
    safetyStock: 3.4,
    modelVersion: "baseline-v1",
    isColdStart: false,
    generatedAt: "2026-10-14T05:06:07.089Z",
  });
  expect(requests.map((r) => r.toJson())).toEqual([
    { sellerId: "s1", listingId: "l1", horizonDays: 14 },
  ]);
});

it("getStockReport reads a generated GetStockReportResponse", async () => {
  const requests: GetStockReportRequest[] = [];
  const at = (iso: string) => Timestamp.fromDate(new Date(iso));
  wire.transport = createRouterTransport(({ service }) => {
    service(AnalyticsQueryService, {
      getStockReport: (req) => {
        requests.push(req);
        return new GetStockReportResponse({
          rows: [
            {
              listingId: "l1",
              variantId: "v2",
              stock: 0,
              outOfStockSince: at("2026-12-31T22:00:00.000Z"),
              outOfStockTime: new Duration({ seconds: 5400n }),
              knownSince: at("2026-12-20T03:00:00.000Z"),
              units30d: 40n,
              revenue30d: 4000000n,
              daysOfCover: 12.5,
              abcClass: AbcClass.B,
            },
            {
              listingId: "l2",
              stock: 2,
              knownSince: at("2026-10-01T00:00:00.000Z"),
            },
          ],
          unitCount: 3,
          outOfStockCount: 1,
          unsoldCount: 2,
        });
      },
    });
  });

  await expect(getStockReport("s1")).resolves.toEqual({
    rows: [
      {
        listingId: "l1",
        variantId: "v2",
        stock: 0,
        outOfStockSince: "2026-12-31T22:00:00.000Z",
        outOfStockHours: 1.5,
        knownSince: "2026-12-20T03:00:00.000Z",
        units30d: 40,
        revenue30d: 4000000,
        daysOfCover: 12.5,
        abcClass: "B",
      },
      {
        listingId: "l2",
        variantId: "",
        stock: 2,
        outOfStockSince: null,
        outOfStockHours: 0,
        knownSince: "2026-10-01T00:00:00.000Z",
        units30d: 0,
        revenue30d: 0,
        daysOfCover: null,
        abcClass: null,
      },
    ],
    unitCount: 3,
    outOfStockCount: 1,
    unsoldCount: 2,
  });
  await getStockReport("s1", "unsold");
  expect(requests.map((r) => r.toJson())).toEqual([
    { sellerId: "s1" },
    {
      sellerId: "s1",
      view: "STOCK_REPORT_VIEW_UNSOLD",
    },
  ]);
});

it("getStockReport throws when the call fails", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(AnalyticsQueryService, {
      getStockReport: () => {
        throw new Error("down");
      },
    });
  });

  await expect(getStockReport("s1")).rejects.toThrow();
});
