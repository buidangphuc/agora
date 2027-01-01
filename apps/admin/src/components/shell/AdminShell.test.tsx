import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));

import { AdminShell } from "./AdminShell";

const OWNER = [
  "insight.view",
  "audit.view",
  "referral.view",
  "plan.view",
  "eval.admin",
  "eval.label",
  "voucher.view",
  "campaign.view",
  "kyc.view",
  "user.view",
  "payout.view",
  "refund.view",
  "dispute.view",
  "payment.view",
  "wallet.view",
  "wallet.adjust",
  "xu.view",
  "moderation.view",
  "moderation.decide",
  "report.view",
  "report.decide",
  "review.view",
  "review.hide",
];

describe("AdminShell", () => {
  it("links the ready admin screens", () => {
    render(
      <AdminShell userName="root" scopes={OWNER}>
        x
      </AdminShell>,
    );
    const nav = screen.getByRole("navigation", { name: "Quản trị" });
    const hrefs = within(nav)
      .getAllByRole("link")
      .map((a) => a.getAttribute("href"));
    expect(hrefs).toEqual([
      "/admin/cockpit",
      "/admin/listings",
      "/admin/reports",
      "/admin/reviews",
      "/admin/disputes",
      "/admin/undos",
      "/admin/payouts/refunds",
      "/admin/payouts",
      "/admin/payments",
      "/admin/wallets",
      "/admin/debts",
      "/admin/adjustments",
      "/admin/xu",
      "/admin/kyc",
      "/admin/users",
      "/admin/audit",
      "/admin/vouchers",
      "/admin/campaigns",
      "/admin/referrals",
      "/admin/plans",
      "/admin/eval/batches",
      "/label",
    ]);
  });

  it("names the payout queue", () => {
    render(
      <AdminShell userName="root" scopes={OWNER}>
        x
      </AdminShell>,
    );
    expect(
      screen.getByRole("link", { name: "Yêu cầu rút tiền" }),
    ).toHaveAttribute("href", "/admin/payouts");
  });

  it("names the review page", () => {
    render(
      <AdminShell userName="root" scopes={OWNER}>
        x
      </AdminShell>,
    );
    expect(screen.getByRole("link", { name: "Đánh giá" })).toHaveAttribute(
      "href",
      "/admin/reviews",
    );
  });

  it("shows the user and a logout button", () => {
    render(
      <AdminShell userName="root" scopes={OWNER}>
        x
      </AdminShell>,
    );
    expect(screen.getByTestId("admin-user")).toHaveTextContent("root");
    expect(screen.getByRole("button", { name: "Đăng xuất" })).toBeVisible();
  });
});
