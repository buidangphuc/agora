import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import { AdminCasesTabs } from "./AdminCasesTabs";

afterEach(cleanup);

describe("AdminCasesTabs", () => {
  it("renders both tabs as links and marks the active one", () => {
    render(<AdminCasesTabs active="disputes" />);
    const disputes = screen.getByRole("link", { name: "Khiếu nại" });
    const referral = screen.getByRole("link", { name: "Thưởng giới thiệu" });
    expect(disputes).toHaveAttribute("href", "/admin/cases?tab=disputes");
    expect(referral).toHaveAttribute("href", "/admin/cases?tab=referral");
    expect(disputes).toHaveAttribute("aria-current", "page");
    expect(referral).not.toHaveAttribute("aria-current");
    expect(screen.getAllByRole("link")).toHaveLength(2);
  });

  it("has no tab of seller documents", () => {
    render(<AdminCasesTabs active="referral" />);
    expect(
      screen.queryByRole("link", { name: "Xác minh người bán" }),
    ).toBeNull();
  });
});
