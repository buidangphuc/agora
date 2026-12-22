/**
 * Server-only gateway module for team-promotion (VoucherService + FlashSaleService),
 * reached — like every other domain — ONLY through the gateway (ARCHITECTURE Rule 1).
 * A per-request client is built from the caller's httpOnly `session` cookie, mirroring
 * orders.ts / cart.ts. No business logic lives here: discounts are computed by
 * team-promotion; this module just forwards and maps proto → plain view types.
 */
import "server-only";

import {
  discountTypeText,
  voucherScopeText,
} from "@fe-platform/contract/views/vouchers";

import { Timestamp } from "@bufbuild/protobuf";

import {
  DiscountType,
  PlanTier,
  type Voucher,
  VoucherScope,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";

import { promotion, tsToString } from "./promotion-shared.js";

export { DiscountType, VoucherScope, PlanTier };

export {
  AdCampaignStatus,
  type ListAdCampaignsResult,
  type ViewAdCampaign,
  adCampaignStatusText,
  createAdCampaign,
  listMyAdCampaigns,
  pauseAdCampaign,
  resumeAdCampaign,
} from "./promotion-ads.js";
export {
  type CreateCampaignInput,
  type MarketingErrorCode,
  type MarketingFailure,
  type MarketingPageInput,
  type MyCampaignRow,
  type MyVoucherRow,
  type VoucherState,
  cancelMyCampaign,
  createCampaign,
  deactivateMyShopVoucher,
  listMyCampaigns,
  listMyShopVouchers,
} from "./promotion-marketing.js";
export {
  type ViewEntitlements,
  type ViewPlan,
  type ViewSubscription,
  cancelSubscription,
  getEntitlements,
  getMySubscription,
  listPlans,
  planTierText,
  subscribe,
} from "./promotion-subscription.js";

export interface ViewVoucher {
  id: string;
  code: string;
  scope: VoucherScope;
  scopeText: string;
  sellerId: string;
  discountType: DiscountType;
  discountTypeText: string;
  discountValue: number;
  minSpend: number;
  maxDiscount: number;
  quota: number;
  used: number;
  startsAt: string;
  endsAt: string;
}

function mapVoucher(v: Voucher): ViewVoucher {
  return {
    id: v.id,
    code: v.code,
    scope: v.scope,
    scopeText: voucherScopeText(v.scope),
    sellerId: v.sellerId,
    discountType: v.discountType,
    discountTypeText: discountTypeText(v.discountType),
    discountValue: Number(v.discountValue),
    minSpend: Number(v.minSpend),
    maxDiscount: Number(v.maxDiscount),
    quota: Number(v.quota),
    used: Number(v.used),
    startsAt: tsToString(v.startsAt),
    endsAt: tsToString(v.endsAt),
  };
}

export interface CreateVoucherInput {
  code: string;
  scope: VoucherScope;
  discountType: DiscountType;
  discountValue: number;
  minSpend: number;
  maxDiscount: number;
  quota: number;
  startsAt?: Date;
  endsAt?: Date;
}

export async function createVoucher(
  input: CreateVoucherInput,
): Promise<ViewVoucher> {
  const startsAt = input.startsAt ?? new Date();
  const endsAt =
    input.endsAt ?? new Date(Date.now() + 30 * 24 * 60 * 60 * 1000);
  const res = await promotion().voucher.createVoucher({
    code: input.code.trim(),
    scope: input.scope,
    discountType: input.discountType,
    discountValue: BigInt(Math.max(0, Math.round(input.discountValue))),
    minSpend: BigInt(Math.max(0, Math.round(input.minSpend))),
    maxDiscount: BigInt(Math.max(0, Math.round(input.maxDiscount))),
    quota: BigInt(Math.max(0, Math.round(input.quota))),
    startsAt: Timestamp.fromDate(startsAt),
    endsAt: Timestamp.fromDate(endsAt),
  });
  if (!res.voucher) throw new Error("create voucher failed");
  return mapVoucher(res.voucher);
}
