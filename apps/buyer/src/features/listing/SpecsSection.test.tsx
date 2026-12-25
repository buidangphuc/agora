import { fireEvent, render, screen, within } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import { variant } from "@/app/(shop)/listing/[id]/pdpFixtures";
import { PurchaseProvider } from "@/features/cart/PurchaseContext";
import { SpecsSection } from "./SpecsSection";
import { VariantSelector } from "./VariantSelector";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push: vi.fn(), replace: vi.fn() }),
  usePathname: () => "/listing/l1",
  useSearchParams: () => new URLSearchParams(),
}));
vi.mock("@/features/cart/actions", () => ({ addToCartAction: vi.fn() }));
vi.mock("@fe-platform/analytics", () => ({ trackEcommerce: vi.fn() }));

const green = variant({
  id: "v1",
  name: "Xanh lá / 256GB",
  options: [
    { group: "color", value: "xanh-la", customText: "" },
    { group: "size", value: "", customText: "256GB" },
  ],
});
const red = variant({
  id: "v2",
  name: "Đỏ",
  options: [{ group: "color", value: "do", customText: "" }],
});

function show(variants: ReturnType<typeof variant>[]) {
  render(
    <PurchaseProvider
      listing={{
        id: "l1",
        title: "Phone",
        categoryId: "c",
        price: 100,
        stock: 10,
        currency: "VND",
        variants,
      }}
      initialVariantId=""
    >
      <VariantSelector />
      <SpecsSection hasSku={false} variants={variants} description="" />
    </PurchaseProvider>,
  );
  return within(
    screen
      .getByRole("heading", { name: "CHI TIẾT SẢN PHẨM" })
      .closest("section") as HTMLElement,
  );
}

it("shows the options of the selected variant with their labels", () => {
  const specs = show([green, red]);
  expect(specs.getByText("Màu sắc")).toBeInTheDocument();
  expect(specs.getByTestId("pdp-option-color")).toHaveTextContent("Xanh lá");
  expect(specs.getByText("Kích cỡ")).toBeInTheDocument();
  expect(specs.getByTestId("pdp-option-size")).toHaveTextContent("256GB");

  fireEvent.click(screen.getByRole("radio", { name: "Đỏ" }));
  expect(specs.getByTestId("pdp-option-color")).toHaveTextContent("Đỏ");
  expect(specs.getByTestId("pdp-option-size")).toHaveTextContent("—");
});

it("leaves out a group that no variant has", () => {
  const specs = show([red]);
  expect(specs.queryByText("Kích cỡ")).not.toBeInTheDocument();
});
