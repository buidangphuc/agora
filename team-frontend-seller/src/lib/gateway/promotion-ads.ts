import "server-only";

import {
  type AdCampaign,
  AdCampaignStatus,
} from "@/generated/platform/promotion/v1/promotion_pb.js";

import { promotion, tsToString } from "./promotion-shared.js";

// ── Sponsored placements (pay-per-slot ad campaigns) ────────────────────────
// Budget/bid are pure inputs; team-promotion runs the auction. This module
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
  status: AdCampaignStatus;
  statusText: string;
  createdAt: string;
}

export function adCampaignStatusText(s: AdCampaignStatus): string {
  switch (s) {
    case AdCampaignStatus.ACTIVE:
      return "Đang chạy";
    case AdCampaignStatus.PAUSED:
      return "Tạm dừng";
    case AdCampaignStatus.PAUSED_BUDGET:
      return "Hết ngân sách";
    case AdCampaignStatus.ENDED:
      return "Đã kết thúc";
    default:
      return "Chưa xác định";
  }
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
    status: c.status,
    statusText: adCampaignStatusText(c.status),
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
  | { ok: true; campaigns: ViewAdCampaign[] }
  | { ok: false };

export async function listMyAdCampaigns(): Promise<ListAdCampaignsResult> {
  try {
    const res = await promotion().sponsored.listMyAdCampaigns(
      {},
      { timeoutMs: AD_TIMEOUT_MS },
    );
    return { ok: true, campaigns: res.campaigns.map(mapAdCampaign) };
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

/** Listing ids to render in sponsored slots for a given context string. */
export async function listSponsoredSlots(
  contextStr: string,
): Promise<string[]> {
  try {
    const res = await promotion().sponsored.listSponsoredSlots({ contextStr });
    return res.listingIds;
  } catch {
    return [];
  }
}
