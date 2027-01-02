import { render, screen } from "@testing-library/react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";

import { Pagination } from "./Pagination";

const hrefFor = (p: number) => `/search?page=${p}`;

describe("Pagination", () => {
  it("renders links to pages 1-5 with page 2 current", () => {
    render(
      <Pagination current={2} total={50} pageSize={10} hrefFor={hrefFor} />,
    );
    for (let p = 1; p <= 5; p++) {
      expect(screen.getByRole("link", { name: `Trang ${p}` })).toHaveAttribute(
        "href",
        hrefFor(p),
      );
    }
    expect(screen.getByRole("link", { name: "Trang 2" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(screen.getByRole("link", { name: "Trang 1" })).not.toHaveAttribute(
      "aria-current",
    );
  });

  it("works as plain server-rendered links", () => {
    const html = renderToStaticMarkup(
      <Pagination current={2} total={50} pageSize={10} hrefFor={hrefFor} />,
    );
    expect(html).toContain('href="/search?page=1"');
    expect(html).toContain('aria-current="page"');
    expect(html).not.toContain("<button");
  });

  it("prev/next are links in the middle and aria-disabled at the bounds", () => {
    const { rerender } = render(
      <Pagination current={1} total={50} hrefFor={hrefFor} />,
    );
    expect(screen.queryByRole("link", { name: "Trang trước" })).toBeNull();
    expect(screen.getByLabelText("Trang trước")).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      hrefFor(2),
    );
    rerender(<Pagination current={5} total={50} hrefFor={hrefFor} />);
    expect(screen.getByLabelText("Trang sau")).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    expect(screen.getByRole("link", { name: "Trang trước" })).toHaveAttribute(
      "href",
      hrefFor(4),
    );
  });

  it("collapses long ranges with ellipses around the current page", () => {
    render(<Pagination current={10} total={200} hrefFor={hrefFor} />);
    const names = screen
      .getAllByRole("link")
      .map((l) => l.getAttribute("aria-label"));
    expect(names).toEqual([
      "Trang trước",
      "Trang 1",
      "Trang 9",
      "Trang 10",
      "Trang 11",
      "Trang 20",
      "Trang sau",
    ]);
  });

  it("renders nothing for a single page and clamps an out-of-range current", () => {
    const { container, rerender } = render(
      <Pagination current={1} total={5} hrefFor={hrefFor} />,
    );
    expect(container).toBeEmptyDOMElement();
    rerender(<Pagination current={99} total={30} hrefFor={hrefFor} />);
    expect(screen.getByRole("link", { name: "Trang 3" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });
});

describe("Pagination with cursors", () => {
  const list = (params: Record<string, string | string[]>, next?: string) => (
    <Pagination pathname="/admin/payouts" params={params} nextCursor={next} />
  );
  const href = (name: string) =>
    screen.getByRole("link", { name }).getAttribute("href");

  it("offers the first, the previous and the next page with the page number", () => {
    render(list({ cursor: "c2", back: "c1", page: "3" }, "c3"));
    expect(screen.getByText("Trang 3")).toHaveAttribute("aria-current", "page");
    expect(href("Trang đầu")).toBe("/admin/payouts");
    expect(href("Trang trước")).toBe("/admin/payouts?cursor=c1&page=2");
    expect(href("Trang sau")).toBe(
      "/admin/payouts?cursor=c3&back=c1&back=c2&page=4",
    );
  });

  it("disables what has no page", () => {
    const { rerender, container } = render(list({}, "c1"));
    for (const name of ["Trang đầu", "Trang trước"]) {
      expect(screen.queryByRole("link", { name })).toBeNull();
      expect(screen.getByText(name)).toHaveAttribute("aria-disabled", "true");
    }
    rerender(list({ cursor: "c1", page: "2" }));
    expect(screen.getByText("Trang sau")).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    rerender(list({}));
    expect(container).toBeEmptyDOMElement();
  });
});

describe("two cursor lists on one page", () => {
  it("pages by its own keys and keeps the other list", () => {
    render(
      <Pagination
        pathname="/admin/adjustments"
        prefix="items"
        label="Phân trang sai lệch"
        params={{ cursor: "a1", page: "2", items: "i2", items_page: "2" }}
        nextCursor="i3"
      />,
    );
    const href = (name: string) =>
      screen.getByRole("link", { name }).getAttribute("href");
    expect(
      screen.getByRole("navigation", { name: "Phân trang sai lệch" }),
    ).toBeInTheDocument();
    expect(href("Trang đầu")).toBe("/admin/adjustments?cursor=a1&page=2");
    expect(href("Trang sau")).toBe(
      "/admin/adjustments?cursor=a1&page=2&items=i3&items_back=i2&items_page=3",
    );
  });
});
