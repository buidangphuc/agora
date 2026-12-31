import { PlanAnalytics } from "../generated/platform/promotion/v1/promotion_pb";
import { type Language, labelOf } from "./labels";

export interface ViewPlanAllowance {
  unlimited: boolean;
  count: bigint;
}

export interface ViewPlanLimits {
  maxListings?: ViewPlanAllowance;
  featuredListings?: ViewPlanAllowance;
  analytics: PlanAnalytics;
  prioritySupport: boolean;
}

export function planBenefits(
  limits: ViewPlanLimits | undefined,
  language?: Language,
): string[] {
  if (!limits) return [];
  const benefit = (code: string, count?: bigint) =>
    labelOf("planBenefit", code, language).replace("{count}", () =>
      String(count),
    );
  const rows: string[] = [];
  const { maxListings, featuredListings, analytics } = limits;
  if (maxListings) {
    rows.push(
      maxListings.unlimited
        ? benefit("LISTINGS_UNLIMITED")
        : benefit("LISTINGS", maxListings.count),
    );
  }
  if (featuredListings?.unlimited) {
    rows.push(benefit("FEATURED_UNLIMITED"));
  } else if (featuredListings && featuredListings.count > 0) {
    rows.push(benefit("FEATURED", featuredListings.count));
  }
  if (analytics !== PlanAnalytics.UNSPECIFIED && PlanAnalytics[analytics]) {
    rows.push(labelOf("planAnalytics", PlanAnalytics[analytics], language));
  }
  if (limits.prioritySupport) rows.push(benefit("PRIORITY_SUPPORT"));
  return rows;
}
