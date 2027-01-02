import "server-only";

import { ConnectError } from "@connectrpc/connect";

import {
  type Plan,
  PlanTier,
  type SellerSubscription,
  SubscriptionStatus,
} from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { planBenefits } from "@fe-platform/contract/views/plans";

import { promotion, tsToIso } from "./promotion-shared.js";

// ── Subscription tiers (seller plans + entitlements) ────────────────────────

export interface ViewPlan {
  id: string;
  tier: PlanTier;
  price: number;
  features: string[];
  termDays: number;
}

export interface ViewSubscription {
  planId: string;
  tier: PlanTier;
  active: boolean;
  currentPeriodEnd: string;
  autoRenew: boolean;
}

export type ActivatedSubscription = Omit<ViewSubscription, "tier"> & {
  tier: keyof typeof PlanTier;
};

export interface ViewAllowance {
  unlimited: boolean;
  count: number;
}

export interface ViewEntitlements {
  tier: PlanTier;
  maxListings: ViewAllowance | null;
  featuredListings?: ViewAllowance;
}

function mapPlan(p: Plan): ViewPlan {
  return {
    id: p.id,
    tier: p.name,
    price: Number(p.price),
    features: planBenefits(p.limits),
    termDays: Number(p.termDays),
  };
}

function mapSubscription(sub?: SellerSubscription): ViewSubscription {
  if (!sub) {
    return {
      planId: "",
      tier: PlanTier.FREE,
      active: false,
      currentPeriodEnd: "",
      autoRenew: false,
    };
  }
  return {
    planId: sub.planId,
    tier: sub.tier,
    active: sub.status === SubscriptionStatus.ACTIVE,
    currentPeriodEnd: tsToIso(sub.currentPeriodEnd),
    autoRenew: sub.autoRenew,
  };
}

export async function getMySubscription(): Promise<ViewSubscription> {
  const res = await promotion().subscription.getMySubscription({});
  return mapSubscription(res.subscription);
}

export async function cancelSubscription(): Promise<ViewSubscription> {
  const res = await promotion().subscription.cancelSubscription({});
  return mapSubscription(res.subscription);
}

export async function listPlans(): Promise<ViewPlan[]> {
  try {
    const res = await promotion().subscription.listPlans({});
    return res.plans.map(mapPlan);
  } catch {
    return [];
  }
}

export async function subscribe(
  planId: string,
): Promise<
  { ok: true; subscription: ViewSubscription } | { ok: false; message: string }
> {
  try {
    const res = await promotion().subscription.subscribe({ planId });
    return { ok: true, subscription: mapSubscription(res.subscription) };
  } catch (err) {
    if (err instanceof ConnectError) throw err;
    return {
      ok: false,
      message: err instanceof Error ? err.message : "Đăng ký gói thất bại.",
    };
  }
}

export async function getEntitlements(
  sellerId: string,
): Promise<ViewEntitlements> {
  try {
    const res = await promotion().subscription.getEntitlements({ sellerId });
    const maxListings = res.planLimits?.maxListings;
    const featured = res.planLimits?.featuredListings;
    return {
      tier: res.plan,
      ...(featured && {
        featuredListings: {
          unlimited: featured.unlimited,
          count: Number(featured.count),
        },
      }),
      maxListings: maxListings
        ? {
            unlimited: maxListings.unlimited,
            count: Number(maxListings.count),
          }
        : null,
    };
  } catch {
    return {
      tier: PlanTier.UNSPECIFIED,
      maxListings: null,
    };
  }
}
