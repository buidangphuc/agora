import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { SellerPagination } from "./SellerPagination";

function draw(params: Record<string, string | string[]>, nextCursor?: string) {
  return render(
    <SellerPagination
      mode="cursor"
      pathname="/seller/orders"
      params={params}
      nextCursor={nextCursor}
    />,
  );
}

const nav = () => screen.getByRole("navigation", { name: "Phân trang" });
const link = (name: string) => within(nav()).getByRole("link", { name });
const noLink = (name: string) =>
  expect(within(nav()).queryByRole("link", { name })).toBeNull();

describe("SellerPagination cursor mode", () => {
  it("Next page uses the returned cursor: page 1 links Trang sau to the next cursor", () => {
    draw({}, "c20");
    expect(link("Trang sau")).toHaveAttribute(
      "href",
      "/seller/orders?cursor=c20&page=2",
    );
    expect(within(nav()).getByText("Trang 1")).toHaveAttribute(
      "aria-current",
      "page",
    );
    noLink("Trang đầu");
    noLink("Trang trước");
  });

  it("Next page uses the returned cursor: page 2 shows Trang đầu without cursor and Trang 2", () => {
    draw({ cursor: "c20", page: "2" }, "c40");
    expect(link("Trang đầu")).toHaveAttribute("href", "/seller/orders");
    expect(within(nav()).getByText("Trang 2")).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("offers the previous page of a cursor list", () => {
    draw({ cursor: "c40", back: "c20", page: "3" }, "c60");
    expect(link("Trang trước")).toHaveAttribute(
      "href",
      "/seller/orders?cursor=c20&page=2",
    );
    expect(link("Trang sau")).toHaveAttribute(
      "href",
      "/seller/orders?cursor=c60&back=c20&back=c40&page=4",
    );
  });

  it("drops an invalid way back", () => {
    const { container } = draw({ back: ["c20", "c40"], page: "abc" });
    expect(container).toBeEmptyDOMElement();
  });

  it("Last page has no next link: without nextHref Trang sau is not rendered", () => {
    draw({ cursor: "c40", page: "3" });
    noLink("Trang sau");
    expect(link("Trang đầu")).toBeInTheDocument();
  });

  it("Last page has no next link: a single page renders no pagination", () => {
    const { container } = draw({});
    expect(container).toBeEmptyDOMElement();
  });
});
