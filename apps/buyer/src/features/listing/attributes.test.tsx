import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

vi.mock("./SelectedSku", () => ({
  SelectedOption: () => null,
  SelectedSku: () => null,
  SelectedStock: () => null,
}));

import { SpecsSection } from "./SpecsSection";

describe("attributes on the product page", () => {
  it("lists brand, origin and weight", () => {
    render(
      <SpecsSection
        brandName="Samsung"
        originCountry="VN"
        weightGrams={1500}
        hasSku={false}
        variants={[]}
        description=""
      />,
    );
    expect(screen.getByText("Samsung")).toBeInTheDocument();
    expect(screen.getByText("Việt Nam")).toBeInTheDocument();
    expect(screen.getByText("1,5 kg")).toBeInTheDocument();
  });

  it("omits what the seller did not give", () => {
    render(<SpecsSection hasSku={false} variants={[]} description="" />);
    for (const label of ["Thương hiệu", "Xuất xứ", "Cân nặng"]) {
      expect(screen.queryByText(label)).not.toBeInTheDocument();
    }
  });
});
