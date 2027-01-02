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
import { hasScope } from "@/lib/gateway/session";
import { ListingStatus } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import ProductsLoading from "./loading";
import ProductsPage from "./page";

const replace = vi.hoisted(() => vi.fn());
vi.mock("next/navigation", () => ({
  useRouter: () => ({ replace }),
  usePathname: () => "/seller/products",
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
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(() => {
    throw new Error("REDIRECT_TO_LOGIN");
  }),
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

async function renderPage(searchParams: Record<string, string> = {}) {
  const ui = await ProductsPage({
    searchParams: Promise.resolve(searchParams),
  });
  await act(async () => {
    render(ui);
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(hasScope).mockReturnValue(true);
  givenListings([]);
});

describe("/seller/products", () => {
  it("is titled like its menu entry and offers to add a product", async () => {
    await renderPage();
    expect(
      screen.getByRole("heading", { level: 1, name: "Tất cả sản phẩm" }),
    ).toBeInTheDocument();
    expect(
      screen.getAllByRole("link", { name: "Thêm sản phẩm" })[0],
    ).toHaveAttribute("href", "/seller/new");
  });

  it("[Status filter runs in listing] status=draft sends statuses DRAFT and shows the returned rows", async () => {
    givenListings([
      listing(1, { status: "draft" }),
      listing(2, { status: "draft" }),
    ]);
    await renderPage({ status: "draft" });
    expect(listMyListings).toHaveBeenCalledWith(
      expect.objectContaining({
        pageSize: 20,
        statuses: [ListingStatus.DRAFT],
      }),
    );
    expect(
      screen.getByRole("link", { name: "Sản phẩm 1" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("link", { name: "Sản phẩm 2" }),
    ).toBeInTheDocument();
  });

  it.each([
    ["published", ListingStatus.PUBLISHED, "Đang bán"],
    ["draft", ListingStatus.DRAFT, "Bản nháp"],
    ["pending_review", ListingStatus.PENDING_REVIEW, "Chờ duyệt"],
    ["rejected", ListingStatus.REJECTED, "Bị từ chối"],
    ["held", ListingStatus.HELD, "Tạm ẩn"],
    ["banned", ListingStatus.BANNED, "Bị khóa"],
  ])(
    "[Every listing status can be filtered] status=%s is offered and sent",
    async (value, status, label) => {
      givenListings([listing(1, { status: value })]);
      await renderPage({ status: value });
      expect(listMyListings).toHaveBeenCalledWith(
        expect.objectContaining({ pageSize: 20, statuses: [status] }),
      );
      expect(screen.getByRole("option", { name: label })).toHaveValue(value);
      expect(screen.getByRole("option", { name: label })).toHaveProperty(
        "selected",
        true,
      );
    },
  );

  it("[Title search runs in listing] q is sent as query and rows are not filtered again in the app", async () => {
    givenListings([listing(1, { title: "Quần jean" })]);
    await renderPage({ q: "áo thun" });
    expect(listMyListings).toHaveBeenCalledWith(
      expect.objectContaining({ pageSize: 20, query: "áo thun" }),
    );
    expect(screen.getByRole("link", { name: "Quần jean" })).toBeInTheDocument();
  });

  it("[Next product page uses the cursor] page 1 links Trang sau with the returned cursor and page=2", async () => {
    vi.mocked(listMyListings).mockResolvedValue({
      items: [listing(1)],
      nextCursor: "cur-2",
      total: 45,
    } as never);
    await renderPage();
    const nav = screen.getByRole("navigation", { name: "Phân trang" });
    const href = within(nav)
      .getByRole("link", { name: "Trang sau" })
      .getAttribute("href") as string;
    const url = new URL(href, "http://x");
    expect(url.pathname).toBe("/seller/products");
    expect(url.searchParams.get("cursor")).toBe("cur-2");
    expect(url.searchParams.get("page")).toBe("2");
  });

  it("[Next product page uses the cursor] opening cursor+page=2 requests that cursor once and shows other rows", async () => {
    vi.mocked(listMyListings).mockResolvedValue({
      items: [listing(21)],
      nextCursor: "",
      total: 45,
    } as never);
    await renderPage({ cursor: "cur-2", page: "2" });
    expect(listMyListings).toHaveBeenCalledWith(
      expect.objectContaining({ cursor: "cur-2", pageSize: 20 }),
    );
    expect(
      vi
        .mocked(listMyListings)
        .mock.calls.filter(([o]) => (o?.cursor ?? "") !== ""),
    ).toHaveLength(1);
    expect(
      screen.getByRole("link", { name: "Sản phẩm 21" }),
    ).toBeInTheDocument();
    const nav = screen.getByRole("navigation", { name: "Phân trang" });
    expect(within(nav).getByText("Trang 2")).toBeInTheDocument();
    expect(within(nav).queryByRole("link", { name: "Trang sau" })).toBeNull();
  });

  it("[An unknown product cursor shows the retry state] retry link goes to /seller without cursor", async () => {
    vi.mocked(listMyListings).mockImplementation((async (opts?: {
      cursor?: string;
    }) => {
      if (opts?.cursor === "not-a-cursor") throw new Error("bad cursor");
      return { items: [], nextCursor: "", total: 0 };
    }) as never);
    await renderPage({ cursor: "not-a-cursor" });
    expect(
      screen.getByText("Không tải được danh sách sản phẩm"),
    ).toBeInTheDocument();
    const retry = screen
      .getAllByRole("link", { name: "Thử lại" })
      .map((a) => a.getAttribute("href"));
    expect(retry).toContain("/seller/products");
    expect(retry.some((h) => h?.includes("cursor"))).toBe(false);
  });

  it("writes the product search into the URL without a page parameter", async () => {
    givenListings([listing(1)]);
    await renderPage({ page: "2" });
    fireEvent.change(screen.getByRole("searchbox", { name: "Tìm sản phẩm" }), {
      target: { value: "iphone" },
    });
    await waitFor(() =>
      expect(replace).toHaveBeenCalledWith("/seller/products?q=iphone"),
    );
  });

  it("offers clearing the filter when a search matches no product", async () => {
    await renderPage({ q: "zzz-no-such-product" });
    expect(screen.getByText("Không có kết quả")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Xóa bộ lọc" })).toHaveAttribute(
      "href",
      "/seller/products",
    );
  });

  it("an Alert with retry replaces the table when the list read fails", async () => {
    vi.mocked(listMyListings).mockRejectedValue(new Error("boom"));
    await renderPage();
    expect(
      screen.getByText("Không tải được danh sách sản phẩm"),
    ).toBeInTheDocument();
    expect(screen.queryByText(/boom/)).toBeNull();
    const retry = screen.getAllByRole("link", { name: "Thử lại" });
    expect(
      retry.some((a) => a.getAttribute("href") === "/seller/products"),
    ).toBe(true);
  });

  it("falls back to defaults for invalid page and status", async () => {
    givenListings([listing(1)]);
    await renderPage({ page: "abc", status: "bogus" });
    expect(listMyListings).toHaveBeenCalledWith(
      expect.objectContaining({ cursor: "", pageSize: 20, statuses: [] }),
    );
    expect(screen.getByRole("link", { name: "Sản phẩm 1" })).toHaveAttribute(
      "href",
      "http://localhost:3000/listing/listing-001",
    );
  });

  it("keeps thumbnails 1:1 and lazy after the first screen", async () => {
    givenListings(Array.from({ length: 8 }, (_, i) => listing(i + 1)));
    await renderPage();
    const imgs = screen.getAllByRole("img", { name: /^Sản phẩm \d$/ });
    expect(imgs).toHaveLength(8);
    expect(imgs[0]).toHaveAttribute("loading", "eager");
    expect(imgs[7]).toHaveAttribute("loading", "lazy");
    for (const img of imgs) {
      expect(img.parentElement).toHaveClass("aspect-square");
    }
  });

  it("never uses the native confirm() for delete", async () => {
    givenListings([listing(1)]);
    const confirm = vi.spyOn(window, "confirm");
    await renderPage();
    expect(
      screen.getByRole("button", { name: "Xóa Sản phẩm 1" }),
    ).toBeInTheDocument();
    expect(confirm).not.toHaveBeenCalled();
  });

  it("shows the empty product state with a call to action", async () => {
    await renderPage();
    const empty = screen.getByText("Shop chưa có sản phẩm").closest("div");
    expect(
      within(empty as HTMLElement).getByRole("link", { name: "Thêm sản phẩm" }),
    ).toHaveAttribute("href", "/seller/new");
  });

  it("[A principal without the seller scope is denied] no rows and no listing call", async () => {
    vi.mocked(hasScope).mockReturnValue(false);
    const ui = await ProductsPage({ searchParams: Promise.resolve({}) });
    expect(ui).toBeNull();
    expect(listMyListings).not.toHaveBeenCalled();
  });

  it("keeps the header and the table in its loading state", () => {
    render(<ProductsLoading />);
    expect(screen.getByTestId("seller-products-skeleton")).toHaveAttribute(
      "aria-busy",
      "true",
    );
  });
});
