import {
  act,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { listMyListings } from "@/lib/gateway/listings";
import { listSellerOrdersPage } from "@/lib/gateway/orders";
import { listMyCampaigns, listMyShopVouchers } from "@/lib/gateway/promotion";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { getOwnShop } from "@/lib/gateway/shop-owner";
import { ListingStatus } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import SellerLoading from "./loading";
import SellerPage from "./page";

const replace = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace }),
  usePathname: () => "/seller",
  redirect: vi.fn(),
  notFound: vi.fn(),
}));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(() => ({
    id: "s",
    name: "s",
    scopes: ["listing.write"],
  })),
  hasScope: vi.fn(),
}));
vi.mock("@/lib/gateway/listings", () => ({
  listMyListings: vi.fn(),
}));
vi.mock("@/lib/gateway/shop-owner", () => ({ getOwnShop: vi.fn() }));
vi.mock("@/lib/gateway/promotion", () => ({
  listMyShopVouchers: vi.fn(),
  listMyCampaigns: vi.fn(),
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("REDIRECT_TO_LOGIN");
  }),
}));
vi.mock("@/lib/gateway/orders", () => ({
  listSellerOrdersPage: vi.fn(),
}));
vi.mock("@/features/listing/actions", () => ({ deleteListingAction: vi.fn() }));

function listing(i: number, over: Record<string, unknown> = {}) {
  return {
    id: `listing-${String(i).padStart(3, "0")}`,
    title: `Sản phẩm ${i}`,
    price: 100000 * i,
    currency: "VND",
    status: "published",
    stock: 50,
    imageUrl: `https://img.test/${i}.png`,
    imageKeys: [],
    ...over,
  };
}

function orderRow(
  id: string,
  status: OrderStatus,
  extra: Record<string, unknown> = {},
) {
  return {
    id,
    status,
    paymentMethod: PaymentMethod.COD,
    shipBy: "",
    ...extra,
    recipientName: "An",
    totalAmount: 250000,
    xuAmount: 0,
    orderValue: 250000,
    createdAt: "01/10/2026",
  };
}

function givenListings(
  items: ReturnType<typeof listing>[],
  total = items.length,
) {
  vi.mocked(listMyListings).mockResolvedValue({
    items,
    nextCursor: "",
    total,
  } as never);
}

function givenOrders(
  orders: ReturnType<typeof orderRow>[],
  statusCounts: Partial<Record<OrderStatus, number>> = {},
) {
  vi.mocked(listSellerOrdersPage).mockResolvedValue({
    orders,
    nextCursor: "",
    total: orders.length,
    statusCounts,
  } as never);
}

async function renderPage(searchParams: Record<string, string> = {}) {
  const ui = await SellerPage({ searchParams: Promise.resolve(searchParams) });
  await act(async () => {
    render(ui);
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(hasScope).mockReturnValue(true);
  givenOrders([]);
  givenListings([]);
  vi.mocked(getOwnShop).mockResolvedValue({
    kind: "found",
    shop: { bannerUrl: "https://cdn/b.png" },
  } as never);
  vi.mocked(listMyShopVouchers).mockResolvedValue({
    ok: true,
    items: [],
    nextCursor: "",
  } as never);
  vi.mocked(listMyCampaigns).mockResolvedValue({
    ok: true,
    items: [],
    nextCursor: "",
  } as never);
});

const kpiRow = () => screen.getByTestId("kpi-row");

describe("/seller Workplace", () => {
  it("[KPIs of a large catalogue] shows counted totals and the to-ship count from status_counts", async () => {
    vi.mocked(listMyListings).mockImplementation((async (opts?: {
      statuses?: ListingStatus[];
      query?: string;
    }) => {
      const published =
        opts?.statuses?.includes(ListingStatus.PUBLISHED) && !opts?.query;
      return {
        items: Array.from({ length: 20 }, (_, i) => listing(i + 1)),
        nextCursor: "n1",
        total: published ? 1200 : 2000,
      };
    }) as never);
    givenOrders([orderRow("o1", OrderStatus.PENDING)], {
      [OrderStatus.PENDING]: 7,
      [OrderStatus.PAID]: 5,
      [OrderStatus.SHIPPED]: 300,
    });
    await renderPage();
    const row = within(kpiRow());
    const cell = (title: string) =>
      row.getByText(title).closest("div") as HTMLElement;
    expect(cell("Tổng sản phẩm")).toHaveTextContent("2.000");
    expect(cell("Đang bán")).toHaveTextContent("1.200");
    expect(cell("Cần gửi")).toHaveTextContent("12");
    expect(screen.queryByRole("link", { name: /^Sản phẩm \d+$/ })).toBeNull();
  });

  it("[KPIs of a large catalogue] makes one 5-row recent call, one bounded to-ship call and walks no cursor", async () => {
    givenListings([listing(1)], 2000);
    await renderPage();
    expect(vi.mocked(listSellerOrdersPage).mock.calls).toEqual([
      [{ pageSize: 5 }],
      [{ statuses: [OrderStatus.PENDING, OrderStatus.PAID], pageSize: 100 }],
    ]);
    for (const [opts] of vi.mocked(listMyListings).mock.calls) {
      expect(opts?.cursor ?? "").toBe("");
    }
  });

  it("[KPI row reflects the seller's data] low stock describes the first page of the listings", async () => {
    vi.mocked(listMyListings).mockResolvedValue({
      items: [listing(1, { stock: 2 }), listing(2)],
      nextCursor: "n1",
      total: 45,
    } as never);
    await renderPage();
    const cell = within(kpiRow())
      .getByText("Sắp hết hàng (≤ 5)")
      .closest("div") as HTMLElement;
    expect(cell).toHaveTextContent(/1$/);
    expect(
      screen.getByText(/"Sắp hết hàng" tính trên 20 sản phẩm đầu tiên/),
    ).toBeInTheDocument();
  });

  it("[Order lifecycle: overdue shipments are highlighted] counts overdue orders of the to-ship page", async () => {
    const hour = 3_600_000;
    const at = (ms: number) => new Date(Date.now() + ms).toISOString();
    vi.mocked(listSellerOrdersPage).mockImplementation((async (opts?: {
      statuses?: OrderStatus[];
    }) => ({
      orders: opts?.statuses
        ? [
            orderRow("o1", OrderStatus.PAID, { shipBy: at(-hour) }),
            orderRow("o2", OrderStatus.PAID, { shipBy: at(hour) }),
          ]
        : [],
      nextCursor: "",
      total: 2,
      statusCounts: { [OrderStatus.PAID]: 2 },
    })) as never);
    await renderPage();
    expect(within(kpiRow()).getByText("Quá hạn: 1")).toBeInTheDocument();
  });

  it("[Order lifecycle: overdue shipments are highlighted] a failed to-ship call only drops the note", async () => {
    vi.mocked(listSellerOrdersPage).mockImplementation((async (opts?: {
      statuses?: OrderStatus[];
    }) => {
      if (opts?.statuses) throw new Error("down");
      return {
        orders: [],
        nextCursor: "",
        total: 0,
        statusCounts: { [OrderStatus.PAID]: 2 },
      };
    }) as never);
    await renderPage();
    expect(within(kpiRow()).getByText("Cần gửi")).toBeInTheDocument();
    expect(screen.queryByText(/Quá hạn/)).toBeNull();
  });

  it("[KPI row reflects the seller's data] no footnote when the first page holds every listing", async () => {
    givenListings([listing(1)], 1);
    await renderPage();
    expect(screen.queryByText(/tính trên/)).toBeNull();
  });

  it("[Orders source down degrades only its blocks] orders failure keeps the listing KPIs", async () => {
    givenListings([listing(1)], 1);
    vi.mocked(listSellerOrdersPage).mockRejectedValue(new Error("down"));
    await renderPage();
    const row = within(kpiRow());
    expect(row.queryByText("Cần gửi")).toBeNull();
    expect(row.getByText("Tổng sản phẩm")).toBeInTheDocument();
    expect(
      screen.getByText("Không tải được danh sách đơn hàng."),
    ).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: "Thử lại" }).length,
    ).toBeGreaterThan(0);
  });

  it("[Listings source down shows the retry state] a listing failure keeps the order blocks", async () => {
    vi.mocked(listMyListings).mockRejectedValue(new Error("boom"));
    givenOrders([orderRow("order-abc12345", OrderStatus.PENDING)], {
      [OrderStatus.PENDING]: 1,
    });
    await renderPage();
    expect(screen.queryByText(/boom/)).toBeNull();
    expect(screen.getByRole("link", { name: "#order-ab" })).toBeInTheDocument();
    expect(within(kpiRow()).getByText("Cần gửi")).toBeInTheDocument();
  });

  it("[A principal without the seller scope is denied] no rows and no listing or order call", async () => {
    vi.mocked(hasScope).mockReturnValue(false);
    const ui = await SellerPage({ searchParams: Promise.resolve({}) });
    render(ui);
    expect(screen.queryByRole("link", { name: /^Sản phẩm/ })).toBeNull();
    expect(screen.queryByTestId("kpi-row")).toBeNull();
    expect(listMyListings).not.toHaveBeenCalled();
    expect(listSellerOrdersPage).not.toHaveBeenCalled();
  });

  it("[Orders source down degrades only its blocks] hides every KPI and shows the notice when no source loaded", async () => {
    vi.mocked(listMyListings).mockRejectedValue(new Error("down"));
    vi.mocked(listSellerOrdersPage).mockRejectedValue(new Error("down"));
    await renderPage();
    expect(screen.queryByTestId("kpi-row")).toBeNull();
    expect(
      screen.getByText("Không tải được số liệu tổng quan."),
    ).toBeInTheDocument();
  });

  it("derives zero values from empty responses", async () => {
    await renderPage();
    const row = within(kpiRow());
    for (const title of [
      "Tổng sản phẩm",
      "Đang bán",
      "Sắp hết hàng (≤ 5)",
      "Cần gửi",
    ]) {
      expect(
        (row.getByText(title).closest("div") as HTMLElement).textContent,
      ).toMatch(/0/);
    }
    expect(screen.queryByText("Hết hàng / Tạm khóa")).toBeNull();
  });

  it("quick actions link to the other seller areas; one brand CTA only", async () => {
    await renderPage();
    expect(screen.getByRole("link", { name: "Ví người bán" })).toHaveAttribute(
      "href",
      "/seller/wallet",
    );
    const primary = screen
      .getAllByRole("link")
      .filter((a) => a.className.includes("bg-action-primary"));
    expect(primary).toHaveLength(1);
    expect(primary[0]).toHaveTextContent("Thêm sản phẩm");
  });

  it("shows an Empty with a link when the seller has no orders", async () => {
    await renderPage();
    const empty = screen.getByText("Chưa có đơn hàng nào").closest("div");
    expect(
      within(empty as HTMLElement).getByRole("link", { name: "Thêm sản phẩm" }),
    ).toHaveAttribute("href", "/seller/new");
  });

  it("lists recent orders linking to their detail page", async () => {
    givenOrders([orderRow("order-abc12345", OrderStatus.PENDING)]);
    await renderPage();
    expect(screen.getByRole("link", { name: "#order-ab" })).toHaveAttribute(
      "href",
      "/seller/orders/order-abc12345",
    );
  });

  it("puts the four KPI cells in one row on desktop", async () => {
    await renderPage();
    expect(kpiRow()).toHaveClass("lg:grid-cols-4");
    expect(kpiRow().children).toHaveLength(4);
  });

  it("leaves the product list to its own page", async () => {
    givenListings([listing(1)]);
    await renderPage();
    expect(screen.queryByRole("searchbox")).toBeNull();
    expect(screen.queryByRole("link", { name: "Sản phẩm 1" })).toBeNull();
  });
});

describe("/seller loading skeleton", () => {
  it("renders the same KPI cells (and so heights) as the page", async () => {
    givenListings([listing(1)]);
    await renderPage();
    const pageRow = screen.getByTestId("kpi-row");
    const pageCells = Array.from(pageRow.children);

    document.body.innerHTML = "";
    render(<SellerLoading />);
    const skeletonRow = screen.getByTestId("kpi-row-skeleton");
    expect(skeletonRow.className).toBe(pageRow.className);
    expect(pageCells).toHaveLength(4);
    expect(skeletonRow.children).toHaveLength(4);
    // Cells share the fixed-height Statistic structure (h-4 title, h-8 value).
    for (const cell of [...pageCells, ...Array.from(skeletonRow.children)]) {
      expect(cell.querySelector(".h-4")).not.toBeNull();
      expect(cell.querySelector(".h-8")).not.toBeNull();
    }
    expect(
      skeletonRow.querySelectorAll('[aria-busy="true"]').length,
    ).toBeGreaterThan(0);
  });
});

describe("/seller getting started card", () => {
  it("getting started uses the principal seller id", async () => {
    await renderPage({ sellerId: "s-other" });
    await waitFor(() => expect(getOwnShop).toHaveBeenCalled());
    const ids = vi.mocked(getOwnShop).mock.calls.map((c) => c[0]);
    expect(ids).toContain("s");
    expect(ids).not.toContain("s-other");
  });

  it("getting started reads each promotion and listing source with page size 1", async () => {
    await renderPage();
    await waitFor(() => expect(listMyShopVouchers).toHaveBeenCalled());
    expect(listMyShopVouchers).toHaveBeenCalledWith(
      expect.objectContaining({ pageSize: 1 }),
    );
    expect(listMyCampaigns).toHaveBeenCalledWith(
      expect.objectContaining({ pageSize: 1 }),
    );
    expect(listMyListings).toHaveBeenCalledWith(
      expect.objectContaining({ pageSize: 1 }),
    );
  });

  it("no card and no calls without seller scope", async () => {
    vi.mocked(getPrincipal).mockReturnValueOnce(null as never);
    await expect(
      SellerPage({ searchParams: Promise.resolve({}) }),
    ).rejects.toThrow("REDIRECT_TO_LOGIN");

    vi.mocked(hasScope).mockReturnValue(false);
    const ui = await SellerPage({ searchParams: Promise.resolve({}) });
    render(ui);
    expect(screen.queryByText("Bắt đầu bán hàng")).toBeNull();
    expect(getOwnShop).not.toHaveBeenCalled();
    expect(listMyListings).not.toHaveBeenCalled();
    expect(listSellerOrdersPage).not.toHaveBeenCalled();
    expect(listMyShopVouchers).not.toHaveBeenCalled();
    expect(listMyCampaigns).not.toHaveBeenCalled();
  });

  it("failed source shows chua ro and the dashboard stays", async () => {
    vi.mocked(listMyListings).mockImplementation(((input?: {
      pageSize?: number;
    }) =>
      input?.pageSize === 1
        ? Promise.reject(new Error("unavailable"))
        : Promise.resolve({
            items: [listing(1)],
            nextCursor: "",
            total: 1,
          })) as never);
    vi.mocked(listMyShopVouchers).mockResolvedValue({
      ok: true,
      items: [{ id: "v1" }],
      nextCursor: "",
    } as never);
    await renderPage();
    expect(await screen.findByText("Bắt đầu bán hàng")).toBeInTheDocument();
    const step = (await screen.findByText("chưa rõ")).closest("li");
    expect(step).toHaveAttribute("data-state", "unknown");
    expect(
      within(step as HTMLElement).getByRole("link", { name: "Thực hiện" }),
    ).toHaveAttribute("href", "/seller/new");
    expect(screen.getByTestId("kpi-row")).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Sản phẩm 1" }),
    ).toBeInTheDocument();
  });

  it("a hanging source does not block the dashboard and the card sits above the KPI row", async () => {
    vi.mocked(getOwnShop).mockReturnValue(new Promise(() => {}) as never);
    await renderPage();
    expect(screen.getByTestId("kpi-row")).toBeInTheDocument();
    expect(screen.getByTestId("getting-started-skeleton")).toBeInTheDocument();
    expect(
      screen
        .getByTestId("getting-started-skeleton")
        .compareDocumentPosition(screen.getByTestId("kpi-row")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("loading skeleton includes the getting started card placeholder above the KPI row", () => {
    render(<SellerLoading />);
    const card = screen.getByTestId("getting-started-skeleton");
    expect(card.getAttribute("aria-busy")).toBe("true");
    expect(
      card.compareDocumentPosition(screen.getByTestId("kpi-row-skeleton")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });
});
