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
  units30d: 0,
  revenue30d: 0,
  daysOfCover: null,
  abcClass: null,
  ...over,
});

const soldOut = item({ variantId: "v1", variantName: "Đỏ / M" });
const young = item({
  listingId: "l2",
  title: "Nón",
  outOfStockHours: 5,
  knownSince: "2026-12-20T03:00:00.000Z",
});

const show = (
  items: StockItem[],
  unitCount = items.length,
  unsold: StockItem[] | null = [],
  unsoldCount = unsold?.length ?? 0,
) =>
  render(
    <StockCard
      report={{
        items,
        unitCount,
        outOfStockCount: items.filter((i) => i.stock === 0).length,
        unsoldCount,
        unsold,
      }}
      retryHref={retryHref}
    />,
  );

const cells = (row: HTMLElement) =>
  within(row)
    .getAllByRole("cell")
    .map(
      (c) =>
        (c.querySelector(":scope > span.md\\:hidden + span") ?? c).textContent,
    );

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
      "0",
      "–",
      "–",
    ]);
    expect(cells(second)).toEqual([
      "Nón",
      "–",
      "0",
      since,
      "5 giờ (từ 20/12/2026)",
      "0",
      "–",
      "–",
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
    expect(cells(second)).toEqual([
      "Áo thun",
      "Xanh",
      "8",
      "–",
      "0 giờ",
      "0",
      "–",
      "–",
    ]);
  });

  it("shows the days that the stock lasts", () => {
    show([
      item({
        variantId: "a",
        stock: 9,
        units30d: 1234,
        daysOfCover: 12.8,
        abcClass: "A",
      }),
      item({
        variantId: "b",
        stock: 1,
        units30d: 60,
        daysOfCover: 0.4,
        abcClass: "B",
      }),
      item({ variantId: "c", stock: 3 }),
    ]);
    const table = screen.getByRole("table", { name: "Tồn kho" });
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((h) => h.textContent)
        .slice(5),
    ).toEqual(["Đã bán 30 ngày", "Đủ bán trong", "Nhóm doanh thu"]);
    const [, ...rows] = within(table).getAllByRole("row");
    expect(rows.map((r) => cells(r).slice(5))).toEqual([
      ["1.234", "khoảng 12 ngày", "A"],
      ["60", "dưới 1 ngày", "B"],
      ["0", "–", "–"],
    ]);
  });

  it("lists the goods that nobody bought for 30 days", () => {
    show([soldOut], 3, [
      item({ listingId: "l7", title: "Ví", stock: 1200 }),
      item({ listingId: "l6", title: "Dép", variantName: "40", stock: 5 }),
    ]);
    const name = "Không bán được trong 30 ngày";
    expect(screen.getByRole("heading", { name })).toBeInTheDocument();
    const table = screen.getByRole("table", { name });
    const [head, ...rows] = within(table).getAllByRole("row");
    expect(
      within(head)
        .getAllByRole("columnheader")
        .map((h) => h.textContent),
    ).toEqual(["Sản phẩm", "Phân loại", "Tồn kho"]);
    expect(rows.map(cells)).toEqual([
      ["Ví", "–", "1.200"],
      ["Dép", "40", "5"],
    ]);
  });

  it("says that every product in stock has a buyer or is new", () => {
    show([soldOut]);
    expect(
      screen.getByText(
        "Mọi sản phẩm còn hàng đều có người mua trong 30 ngày qua, hoặc mới đăng bán",
      ),
    ).toBeInTheDocument();
    expect(screen.getAllByRole("table")).toHaveLength(1);
  });

  it("a failed list of unsold goods shows its error and the retry link", () => {
    show([soldOut], 1, null, 4);
    expect(
      screen.getByText("Không tải được danh sách hàng không bán được."),
    ).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Thử lại" })).toHaveAttribute(
      "href",
      retryHref,
    );
    expect(screen.getAllByRole("table")).toHaveLength(1);
  });

  it("a unit first seen without stock sold out earlier", () => {
    const first = "2026-12-20T03:00:00.000Z";
    show([
      item({ variantId: "a", outOfStockSince: first, knownSince: first }),
      item({ variantId: "b" }),
    ]);
    const at = (iso: string) =>
      new Date(iso).toLocaleString("vi-VN", { timeZone: "Asia/Ho_Chi_Minh" });
    const [, never, seen] = screen.getAllByRole("row");
    expect(cells(never)[3]).toBe(`trước ${at(first)}`);
    expect(cells(seen)[3]).toBe(at("2026-12-28T17:30:00.000Z"));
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

  it("says when a cash order counts", () => {
    const line = "Đơn COD được tính khi hoàn tất.";
    const withUnits = show([soldOut]);
    expect(screen.getAllByText(line)).toHaveLength(1);
    expect(
      screen.getByText("1 trên 1 mặt hàng đang hết hàng").nextElementSibling,
    ).toHaveTextContent(line);
    withUnits.unmount();
    const empty = show([]);
    expect(screen.queryByText(line)).toBeNull();
    empty.unmount();
    render(<StockCard report={null} retryHref={retryHref} />);
    expect(screen.queryByText(line)).toBeNull();
  });

  it("has no axe violations", async () => {
    vi.useRealTimers();
    const { container } = show([soldOut, young], 3, [
      item({ listingId: "l7", title: "Ví", stock: 4 }),
    ]);
    expect(await violations(container)).toEqual([]);
  });
});
