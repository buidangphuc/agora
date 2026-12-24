import { render, screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));

import { AdminShell } from "./AdminShell";
import { ADMIN_NAV, visibleNav } from "./nav";

describe("AdminShell", () => {
  it("links the ready admin screens", () => {
    render(<AdminShell userName="root">x</AdminShell>);
    const nav = screen.getByRole("navigation", { name: "Quản trị" });
    const hrefs = within(nav)
      .getAllByRole("link")
      .map((a) => a.getAttribute("href"));
    expect(hrefs).toEqual([
      "/admin/cockpit",
      "/admin/listings",
      "/admin/cases",
      "/admin/reviews",
      "/admin/payouts",
      "/admin/users",
      "/admin/audit",
      "/admin/vouchers",
      "/admin/campaigns",
      "/admin/plans",
    ]);
  });

  it("names the payout queue", () => {
    render(<AdminShell userName="root">x</AdminShell>);
    expect(
      screen.getByRole("link", { name: "Yêu cầu rút tiền" }),
    ).toHaveAttribute("href", "/admin/payouts");
  });

  it("names the review page", () => {
    render(<AdminShell userName="root">x</AdminShell>);
    expect(screen.getByRole("link", { name: "Đánh giá" })).toHaveAttribute(
      "href",
      "/admin/reviews",
    );
  });

  it("has no hidden placeholder left", () => {
    expect(ADMIN_NAV.filter((i) => !i.ready)).toEqual([]);
    expect(visibleNav()).toEqual(ADMIN_NAV.slice());
  });

  it("shows the user and a logout button", () => {
    render(<AdminShell userName="root">x</AdminShell>);
    expect(screen.getByTestId("admin-user")).toHaveTextContent("root");
    expect(screen.getByRole("button", { name: "Đăng xuất" })).toBeVisible();
  });
});
