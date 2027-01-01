import { render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { violations } from "@fe-platform/ui/testing/axe";

import { StockCard, type StockItem } from "./StockCard";

const retryHref = "/seller/analytics?range=7d";

const item = (over: Partial<StockItem>): StockItem => ({
  listingId: "l1",
  variantId: "",
  title: "Áo thun",
  variantName: "",
  stock: 0,
  outOfStockSince: "2026-12-28T17:30:00.000Z",
  outOfStockHours: 84,
  knownSince: "2026-10-01T00:00:00.000Z",
  ...over,
});

const soldOut = item({ variantId: "v1", variantName: "Đỏ / M" });
const young = item({
  listingId: "l2",
  title: "Nón",
  outOfStockHours: 5,
  knownSince: "2026-12-20T03:00:00.000Z",
});

const show = (items: StockItem[], unitCount = items.length) =>
  render(
    <StockCard
      report={{
        items,
        unitCount,
        outOfStockCount: items.filter((i) => i.stock === 0).length,
      }}
      retryHref={retryHref}
    />,
  );

const cells = (row: HTMLElement) =>
  within(row)
    .getAllByRole("cell")
    .map((c) => c.textContent);

beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2027-01-01T03:00:00.000Z"));
});
afterEach(() => vi.useRealTimers());

describe("StockCard", () => {
  it("shows the time out of stock and since when a unit is known", () => {
    show([soldOut, young]);
    const card = within(screen.getByTestId("stock-card"));
    expect(card.getByText("Tồn kho", { selector: "h3" })).toBeInTheDocument();
    expect(
      card.getByText("2 trên 2 mặt hàng đang hết hàng"),
    ).toBeInTheDocument();
    const table = card.getByRole("table", { name: "Tồn kho" });
    const [, first, second] = within(table).getAllByRole("row");
    const since = new Date("2026-12-28T17:30:00.000Z").toLocaleString("vi-VN", {
      timeZone: "Asia/Ho_Chi_Minh",
    });
    expect(cells(first)).toEqual([
      "Áo thun",
      "Đỏ / M",
      "0",
      since,
      "3 ngày 12 giờ",
    ]);
    expect(cells(second)).toEqual([
      "Nón",
      "–",
      "0",
      since,
      "5 giờ (từ 20/12/2026)",
    ]);
  });

  it("keeps the order, marks a unit with stock and shows the variant id without a name", () => {
    show(
      [
        item({ variantId: "v9" }),
        item({
          variantId: "v2",
          variantName: "Xanh",
          stock: 8,
          outOfStockSince: null,
          outOfStockHours: 0,
        }),
      ],
      48,
    );
    expect(
      screen.getByText("1 trên 48 mặt hàng đang hết hàng"),
    ).toBeInTheDocument();
    const [, first, second] = screen.getAllByRole("row");
    expect(cells(first)[1]).toBe("v9");
    expect(cells(second)).toEqual(["Áo thun", "Xanh", "8", "–", "0 giờ"]);
  });

  it("says that nothing is on sale", () => {
    show([]);
    expect(screen.getByText("Chưa có sản phẩm đang bán")).toBeInTheDocument();
    expect(screen.queryByRole("table")).toBeNull();
    expect(screen.queryByText(/mặt hàng đang hết hàng/)).toBeNull();
  });

  it("a failed report shows the retry link and no number", () => {
    render(<StockCard report={null} retryHref={retryHref} />);
    expect(
      screen.getByText("Không tải được dữ liệu tồn kho."),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      retryHref,
    );
    expect(screen.getByTestId("stock-card").textContent).not.toMatch(/\d/);
  });

  it("has no axe violations", async () => {
    vi.useRealTimers();
    const { container } = show([soldOut, young]);
    expect(await violations(container)).toEqual([]);
  });
});
