import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import SellerOrderDetailLoading from "./loading";

describe("Order page statement card loading", () => {
  it("has the skeleton of the statement card", () => {
    render(<SellerOrderDetailLoading />);
    expect(screen.getByTestId("statement-skeleton")).toBeInTheDocument();
  });
});
