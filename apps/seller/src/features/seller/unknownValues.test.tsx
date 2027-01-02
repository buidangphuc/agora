import type { DiscountType } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import type { VerificationStatus } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { ShopStatusCard } from "./ShopStatusCard";
import { VoucherTab } from "./marketing/VoucherTab";
import { VerificationPanel } from "./verification/VerificationPanel";

vi.mock("./actions", () => ({
  closeShopAction: vi.fn(),
  reopenShopAction: vi.fn(),
}));
vi.mock("./actions.js", () => ({}));
vi.mock("./verification/actions", () => ({
  createKycUploadUrlAction: vi.fn(),
  submitKycAction: vi.fn(),
}));
vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("@fe-platform/ui/adapters/ToastProvider", () => ({
  useToast: () => ({ success: vi.fn(), error: vi.fn() }),
}));

describe("values that this build does not know", () => {
  it("shows an unknown KYC status as unknown with no upload form", () => {
    const { container } = render(
      <VerificationPanel status={99 as VerificationStatus} />,
    );
    expect(screen.getByText("Không xác định")).toBeTruthy();
    expect(container.querySelectorAll('input[type="file"]').length).toBe(0);
  });

  it("offers neither close nor reopen for an unknown shop status", () => {
    render(<ShopStatusCard shopId="s1" status="unknown" suspendReason="" />);
    expect(screen.getByText("Không xác định")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("shows an unknown discount type as unknown and not as money", () => {
    render(
      <VoucherTab
        rows={[
          {
            id: "v1",
            code: "A1",
            discountType: 99 as DiscountType,
            discountValue: 5000,
            minSpend: 0,
            maxDiscount: 0,
            quota: 0,
            used: 0,
            startsAt: "",
            endsAt: "",
            active: true,
            state: "active",
          },
        ]}
      />,
    );
    expect(screen.queryByText(/5\.000đ/)).toBeNull();
    expect(screen.getByText(/Không xác định/)).toBeTruthy();
  });
});
