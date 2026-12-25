import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ProductView } from "../../../lib/products";
import { ProductsView } from "./ProductsView";

const product = (description: string): ProductView => ({
  id: "p1",
  title: "Lamp",
  description,
  price: "250,000 VND",
  published: true,
  stock: 1,
  variants: [],
});

describe("ProductsView", () => {
  it("leaves no empty line for a product without a description", () => {
    const { container, rerender } = render(
      <ProductsView query="lamp" products={[product("")]} />,
    );
    expect(screen.queryByText("Lamp")).not.toBeNull();
    expect(container.querySelectorAll("li p")).toHaveLength(1);
    rerender(<ProductsView query="" products={[product("Desk lamp")]} />);
    expect(screen.queryByText("Desk lamp")).not.toBeNull();
  });

  it("shows the picture of a product that has one", () => {
    const { container } = render(
      <ProductsView
        query=""
        products={[
          { ...product(""), imageUrl: "https://media.test/a.png" },
          { ...product(""), id: "p2" },
        ]}
      />,
    );
    const pictures = container.querySelectorAll("li img");
    expect(pictures).toHaveLength(1);
    expect(pictures[0]?.getAttribute("src")).toBe("https://media.test/a.png");
  });
});
