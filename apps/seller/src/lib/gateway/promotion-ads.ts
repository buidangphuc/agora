import "server-only";

import {
  type AdCampaign,
  AdCampaignStatus,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

import { promotion, tsToString } from "./promotion-shared.js";

// ── Sponsored placements (pay-per-slot ad campaigns) ────────────────────────
// Budget/bid are pure inputs; the promotion service runs the auction. This module
// forwards + maps proto → view types.

export { AdCampaignStatus };

export interface ViewAdCampaign {
  id: string;
  sellerId: string;
  listingId: string;
  budget: number;
  bid: number;
  spent: number;
  impressions: number;
  clicks: number;
  unbilledClicks: number;
  status: AdCampaignStatus;
  createdAt: string;
}

function mapAdCampaign(c: AdCampaign): ViewAdCampaign {
  return {
    id: c.id,
    sellerId: c.sellerId,
    listingId: c.listingId,
    budget: Number(c.budget),
    bid: Number(c.bid),
    spent: Number(c.spent),
    impressions: Number(c.impressions),
    clicks: Number(c.clicks),
    unbilledClicks: Number(c.unbilledClicks),
    status: c.status,
    createdAt: tsToString(c.createdAt),
  };
}

export async function createAdCampaign(
  listingId: string,
  budget: number,
  bid: number,
): Promise<ViewAdCampaign> {
  const res = await promotion().sponsored.createAdCampaign({
    listingId,
    budget: BigInt(Math.max(0, Math.round(budget))),
    bid: BigInt(Math.max(0, Math.round(bid))),
  });
  if (!res.campaign) throw new Error("create ad campaign failed");
  return mapAdCampaign(res.campaign);
}

const AD_TIMEOUT_MS = 2000;

export type ListAdCampaignsResult =
  | { ok: true; campaigns: ViewAdCampaign[]; limits: ViewAdLimits }
  | { ok: false };

export interface ViewAdLimits {
  minBid: number;
  maxBid: number;
  maxBudget: number;
}

export async function listMyAdCampaigns(): Promise<ListAdCampaignsResult> {
  try {
    const res = await promotion().sponsored.listMyAdCampaigns(
      {},
      { timeoutMs: AD_TIMEOUT_MS },
    );
    return {
      ok: true,
      campaigns: res.campaigns.map(mapAdCampaign),
      limits: {
        minBid: Number(res.minBid),
        maxBid: Number(res.maxBid),
        maxBudget: Number(res.maxBudget),
      },
    };
  } catch {
    return { ok: false };
  }
}

export async function pauseAdCampaign(
  campaignId: string,
): Promise<ViewAdCampaign> {
  const res = await promotion().sponsored.pauseAdCampaign(
    { campaignId },
    { timeoutMs: AD_TIMEOUT_MS },
  );
  if (!res.campaign) throw new Error("pause ad campaign failed");
  return mapAdCampaign(res.campaign);
}

export async function resumeAdCampaign(
  campaignId: string,
): Promise<ViewAdCampaign> {
  const res = await promotion().sponsored.resumeAdCampaign(
    { campaignId },
    { timeoutMs: AD_TIMEOUT_MS },
  );
  if (!res.campaign) throw new Error("resume ad campaign failed");
  return mapAdCampaign(res.campaign);
}
