import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("./actions", () => ({ redeemReferralAction: vi.fn() }));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));

import { RedeemReferralForm } from "./RedeemReferralForm";

describe("age limit of a referral code", () => {
  it("states the days of the service", () => {
    render(<RedeemReferralForm maxAccountAgeSeconds={3 * 86400} />);
    expect(screen.getByText(/trong 3 ngày đầu/)).toBeInTheDocument();
  });

  it("states no number when the service gave none", () => {
    render(<RedeemReferralForm maxAccountAgeSeconds={0} />);
    expect(screen.queryByText(/\d+ ngày/)).not.toBeInTheDocument();
    expect(screen.getByText(/chưa có đơn hoàn thành/)).toBeInTheDocument();
  });
});
