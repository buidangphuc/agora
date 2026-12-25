import { render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import { LiveFlashSaleStock } from "./LiveFlashSaleStock";

vi.mock("@/components/flashsale/actions", () => ({
  getFlashSaleStockAction: vi.fn(() => new Promise(() => {})),
}));

const campaign = {
  id: "fs1",
  salePrice: 499_000,
  stockCap: 50,
  perBuyerLimit: 2,
  stockSold: 0,
  remaining: 50,
};

it("names the limit per buyer only when the campaign has one", () => {
  const { rerender } = render(
    <LiveFlashSaleStock listingId="l1" campaign={campaign} />,
  );
  expect(screen.getByText("Tối đa 2 sản phẩm mỗi người")).toBeVisible();
  rerender(
    <LiveFlashSaleStock
      listingId="l1"
      campaign={{ ...campaign, perBuyerLimit: 0 }}
    />,
  );
  expect(screen.queryByText(/mỗi người/)).toBeNull();
});
