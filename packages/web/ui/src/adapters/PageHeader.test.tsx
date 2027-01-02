import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { violations } from "../testing/axe";
import { PageHeader } from "./PageHeader";

describe("PageHeader", () => {
  it("the title is 24 px, and 30 px on desktop for the buyer only", () => {
    render(
      <>
        <PageHeader app="work" title="Đơn hàng" />
        <PageHeader app="buyer" title="Giỏ hàng" />
      </>,
    );
    const work = screen.getByRole("heading", { level: 1, name: "Đơn hàng" });
    const buyer = screen.getByRole("heading", { level: 1, name: "Giỏ hàng" });
    expect(work).toHaveClass("text-2xl");
    expect(work).not.toHaveClass("lg:text-3xl");
    expect(buyer).toHaveClass("text-2xl", "lg:text-3xl");
  });

  it("shows description, actions and a back link", async () => {
    render(
      <PageHeader
        app="work"
        title="Đơn 12"
        description="Đặt hôm nay"
        actions={<button type="button">In</button>}
        back={{ href: "/orders", label: "Đơn hàng" }}
      />,
    );
    expect(screen.getByRole("link", { name: "Đơn hàng" })).toHaveAttribute(
      "href",
      "/orders",
    );
    expect(screen.getByText("Đặt hôm nay")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "In" })).toBeInTheDocument();
    expect(await violations(document.body)).toEqual([]);
  });
});
