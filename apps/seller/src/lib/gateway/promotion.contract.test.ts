import { Timestamp } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { SponsoredService } from "@fe-platform/contract/platform/promotion/v1/promotion_connect";
import { ListMyAdCampaignsResponse } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { AdCampaignStatus, listMyAdCampaigns } from "./promotion.js";

it("listMyAdCampaigns reads a generated ListMyAdCampaignsResponse", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(SponsoredService, {
      listMyAdCampaigns: () =>
        new ListMyAdCampaignsResponse({
          campaigns: [
            {
              id: "c1",
              sellerId: "s1",
              listingId: "l1",
              budget: 50000n,
              bid: 1000n,
              spent: 2000n,
              impressions: 3n,
              clicks: 1n,
              unbilledClicks: 7n,
              status: AdCampaignStatus.ACTIVE,
              createdAt: Timestamp.fromDate(
                new Date("2026-10-14T05:00:00.000Z"),
              ),
            },
            { id: "c2", status: AdCampaignStatus.PAUSED_BUDGET },
          ],
        }),
    });
  });

  const result = await listMyAdCampaigns();
  expect(result).toMatchObject({
    ok: true,
    campaigns: [
      {
        id: "c1",
        sellerId: "s1",
        listingId: "l1",
        budget: 50000,
        bid: 1000,
        spent: 2000,
        impressions: 3,
        clicks: 1,
        unbilledClicks: 7,
        status: AdCampaignStatus.ACTIVE,
        statusText: "Đang chạy",
        createdAt: "14/10/2026",
      },
      { id: "c2", statusText: "Hết ngân sách" },
    ],
  });
});
