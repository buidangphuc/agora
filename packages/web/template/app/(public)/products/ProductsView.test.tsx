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
    expect(screen.getByText("Lamp")).toBeInTheDocument();
    expect(container.querySelectorAll("li p")).toHaveLength(1);
    rerender(<ProductsView query="" products={[product("Desk lamp")]} />);
    expect(screen.getByText("Desk lamp")).toBeInTheDocument();
  });
});
