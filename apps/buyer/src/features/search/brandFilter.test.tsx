import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn() }),
  useSearchParams: () => new URLSearchParams(),
}));

import { EMPTY_FACETS } from "@/lib/gateway/search";
import { ActiveFilters } from "./ActiveFilters";
import { FilterSidebar } from "./FilterSidebar";
import { parseSearchParams } from "./domain/url";

vi.mock("@/lib/gateway/search", () => ({
  EMPTY_FACETS: {
    categories: [],
    priceRanges: [],
    ratings: [],
    sellers: [],
    tags: [],
    skus: [],
    brands: [],
  },
}));

describe("filter by brand", () => {
  it("offers the brands of the facet by their names", () => {
    render(
      <FilterSidebar
        facets={{ ...EMPTY_FACETS, brands: [{ key: "SAMSUNG", count: 2 }] }}
        categories={[]}
        brandNames={{ SAMSUNG: "Samsung" }}
      />,
    );
    const link = screen.getAllByRole("link", { name: /Samsung/ })[0];
    expect(link).toHaveAttribute("href", "/search?brand=SAMSUNG");
  });

  it("shows the chosen brand as a removable filter", () => {
    render(
      <ActiveFilters
        state={parseSearchParams({ brand: "SAMSUNG" })}
        brandName="Samsung"
      />,
    );
    expect(screen.getByText("Thương hiệu: Samsung")).toBeInTheDocument();
  });
});
