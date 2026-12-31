import { describe, expect, it } from "vitest";

import { PlanAnalytics } from "../generated/platform/promotion/v1/promotion_pb";
import { planBenefits } from "./plans";

const allowance = (count: number, unlimited = false) => ({
  unlimited,
  count: BigInt(count),
});

describe("planBenefits", () => {
  it("writes the free plan without a featured row", () => {
    expect(
      planBenefits({
        maxListings: allowance(10),
        featuredListings: allowance(0),
        analytics: PlanAnalytics.BASIC,
        prioritySupport: false,
      }),
    ).toEqual(["Đăng tối đa 10 tin", "Thống kê cơ bản"]);
  });

  it("writes the unlimited rows and priority support", () => {
    expect(
      planBenefits({
        maxListings: allowance(0, true),
        featuredListings: allowance(0, true),
        analytics: PlanAnalytics.ADVANCED,
        prioritySupport: true,
      }),
    ).toEqual([
      "Đăng tin không giới hạn",
      "Tin nổi bật không giới hạn",
      "Thống kê nâng cao",
      "Hỗ trợ ưu tiên",
    ]);
  });

  it("writes a featured count", () => {
    expect(
      planBenefits({
        maxListings: allowance(100),
        featuredListings: allowance(5),
        analytics: PlanAnalytics.ADVANCED,
        prioritySupport: false,
      }),
    ).toEqual([
      "Đăng tối đa 100 tin",
      "5 tin nổi bật mỗi tháng",
      "Thống kê nâng cao",
    ]);
  });

  it("gives no row for missing limits or an unknown analytics level", () => {
    expect(planBenefits(undefined)).toEqual([]);
    expect(
      planBenefits({
        analytics: 99 as PlanAnalytics,
        prioritySupport: false,
      }),
    ).toEqual([]);
  });
});
