import { createRouterTransport } from "@connectrpc/connect";
import { render, screen, within } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import { AnalyticsQueryService } from "@fe-platform/contract/platform/analytics/v1/analytics_connect";
import {
  GetAiSurfaceReportResponse,
  GetExperimentReadoutResponse,
  GetRecommendationPerformanceResponse,
  GetRetentionCohortsResponse,
  GetSearchPerformanceResponse,
} from "@fe-platform/contract/platform/analytics/v1/analytics_pb";
import { AccountAdminService } from "@fe-platform/contract/platform/identity/v1/identity_connect";
import { GetAccountStatsResponse } from "@fe-platform/contract/platform/identity/v1/identity_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("@/lib/gateway/session", () => ({ getToken: () => "test-token" }));

import { fetchInsights, parseInsightParams } from "@/lib/gateway/insights";
import { InsightsSection } from "./InsightsSection";

function rows(testId: string): string[][] {
  return within(screen.getByTestId(testId))
    .getAllByRole("row")
    .slice(1)
    .map((row) =>
      within(row)
        .queryAllByRole("cell")
        .map((cell) => cell.textContent ?? ""),
    )
    .filter((cells) => cells.length > 0);
}

it("the four panels render generated responses", async () => {
  const asked: Record<string, number | string> = {};
  const perf = {
    placementId: "home_feed",
    impressions: 40n,
    itemImpressions: 1200n,
    clicks: 60n,
    addToCarts: 12n,
    purchases: 3n,
    ctr: 0.05,
    conversionRate: 0.0025,
  };
  wire.transport = createRouterTransport(({ service }) => {
    service(AnalyticsQueryService, {
      getRecommendationPerformance: (req) => {
        asked.windowHours = req.windowHours;
        return new GetRecommendationPerformanceResponse({
          rows: [
            { ...perf, modelVersion: "gen-1" },
            { ...perf, modelVersion: "gen-2", clicks: 90n, ctr: 0.075 },
          ],
          fallback: [{ placementId: "home_feed", fallbackShare: 0.125 }],
        });
      },
      getSearchPerformance: () => new GetSearchPerformanceResponse(),
      getRetentionCohorts: (req) => {
        asked.weeks = req.weeks;
        return new GetRetentionCohortsResponse({
          cohorts: [
            {
              cohortWeek: "2026-09-28",
              cohortSize: 3n,
              d1: 2 / 3,
              d7: 1 / 3,
              d30: 0,
              weeklyActive: [1, 0.5],
              repeatPurchase30d: 0.25,
            },
          ],
        });
      },
      getExperimentReadout: (req) => {
        asked.flag = req.flag;
        return new GetExperimentReadoutResponse({
          windowDays: 7,
          variants: [
            {
              variant: "control",
              exposed: 200n,
              converted: 20n,
              rate: 0.1,
              ciLow: 0.066,
              ciHigh: 0.149,
            },
          ],
        });
      },
      getAiSurfaceReport: () =>
        new GetAiSurfaceReportResponse({
          rows: [
            {
              surface: "assistant",
              modelVersion: "mock:v1",
              shown: 10n,
              accepted: 4n,
              edited: 1n,
              dismissed: 2n,
            },
          ],
        }),
    });
    service(AccountAdminService, {
      getAccountStats: () =>
        new GetAccountStatsResponse({
          weeks: [{ week: "2026-09-28", newAccounts: 4n }],
          personalisation: { accepted: 30n, refused: 10n, noAnswer: 5n },
        }),
    });
  });

  const params = parseInsightParams({ window: "72", weeks: "4", flag: "f1" });
  render(
    <InsightsSection
      insights={await fetchInsights(params)}
      params={params}
      flagText="f1"
    />,
  );

  expect(asked).toEqual({ windowHours: 72, weeks: 4, flag: "f1" });
  expect(rows("insights_placements")).toEqual([
    ["home_feed", "gen-1", "40", "1,200", "60", "12", "3", "5.0%", "0.3%"],
    ["home_feed", "gen-2", "40", "1,200", "90", "12", "3", "7.5%", "0.3%"],
  ]);
  expect(screen.getByTestId("insights_placements")).toHaveTextContent(
    "home_feed: fallback 12.5%",
  );
  expect(rows("insights_retention")).toEqual([
    [
      "2026-09-28",
      "3",
      "4",
      "75.0%",
      "66.7%",
      "33.3%",
      "0.0%",
      "25.0%",
      "100.0% · 50.0%",
    ],
  ]);
  expect(screen.getByTestId("insights_accounts")).toHaveTextContent("75.0%");
  expect(rows("insights_experiments")).toEqual([
    ["control", "200", "20", "10.0%", "6.6% – 14.9%"],
  ]);
  expect(rows("insights_ai_surfaces")).toEqual([
    ["assistant", "mock:v1", "10", "4", "1", "2", "40.0%", "20.0%"],
  ]);
});
