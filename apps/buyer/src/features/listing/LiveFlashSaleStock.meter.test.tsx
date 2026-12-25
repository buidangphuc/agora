import { act, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

import { getFlashSaleStockAction } from "@/components/flashsale/actions";
import { LiveFlashSaleStock } from "./LiveFlashSaleStock";

vi.mock("@/components/flashsale/actions", () => ({
  getFlashSaleStockAction: vi.fn(),
}));

const POLL_MS = 5000;
const campaign = {
  id: "fs1",
  salePrice: 499_000,
  stockCap: 50,
  perBuyerLimit: 0,
  stockSold: 0,
  remaining: 50,
};

const wait = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

const meter = () => screen.getByTestId("flash-sale-stock");

beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(getFlashSaleStockAction).mockReset();
});
afterEach(() => vi.useRealTimers());

it("shows price and remaining, updates on poll, keeps the last value on error, renders nothing without a campaign", async () => {
  vi.mocked(getFlashSaleStockAction)
    .mockResolvedValueOnce({ remaining: 47, stockCap: 50 })
    .mockResolvedValueOnce({ remaining: 40, stockCap: 50 })
    .mockRejectedValueOnce(new Error("unavailable"));
  const { container, rerender } = render(
    <LiveFlashSaleStock listingId="l1" campaign={campaign} />,
  );
  expect(container).toHaveTextContent("₫499.000");
  expect(meter()).toHaveAttribute("data-stock-cap", "50");
  expect(meter()).toHaveAttribute("data-remaining", "50");

  await wait(0);
  expect(getFlashSaleStockAction).toHaveBeenCalledWith("fs1");
  expect(meter()).toHaveAttribute("data-remaining", "47");
  expect(meter()).toHaveAttribute("data-stock-cap", "50");
  expect(container).toHaveTextContent("ĐÃ BÁN 3 / 50");

  await wait(POLL_MS);
  expect(meter()).toHaveAttribute("data-remaining", "40");

  await wait(POLL_MS);
  expect(getFlashSaleStockAction).toHaveBeenCalledTimes(3);
  expect(meter()).toHaveAttribute("data-remaining", "40");

  rerender(<LiveFlashSaleStock listingId="l1" campaign={null} />);
  expect(container).toBeEmptyDOMElement();
});
