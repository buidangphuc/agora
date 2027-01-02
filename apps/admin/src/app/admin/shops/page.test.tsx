import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { getPrincipal } from "@/lib/gateway/session";
import { listShops } from "@/lib/gateway/shops";

import ShopsPage from "./page";

vi.mock("next/navigation", () => ({
  redirect: vi.fn(),
  notFound: vi.fn(),
  useRouter: () => ({ refresh: vi.fn(), push: vi.fn() }),
}));
vi.mock("next/cache", () => ({ revalidatePath: vi.fn() }));
vi.mock("@/lib/gateway/session", () => ({
  getPrincipal: vi.fn(),
  getToken: () => "t",
}));
vi.mock("@fe-platform/session/guest-guard", () => ({
  redirectGuestToLogin: vi.fn(),
}));
vi.mock("@/lib/gateway/shops", () => ({
  listShops: vi.fn(),
  setShopSuspension: vi.fn(),
}));

const open = async (params: Record<string, string>) =>
  render(await ShopsPage({ searchParams: Promise.resolve(params) }));

const as = (...scopes: string[]) =>
  vi.mocked(getPrincipal).mockReturnValue({ id: "a", name: "A", scopes });

beforeEach(() => {
  vi.clearAllMocks();
  as("shop.view");
  vi.mocked(listShops).mockResolvedValue({
    status: "ok",
    nextCursor: "c2",
    rows: [
      {
        shopId: "s-1",
        ownerId: "u-1",
        name: "Shop An",
        slug: "shop-an",
        province: 1,
        status: "suspended",
        suspendReason: "hàng giả",
      },
    ],
  });
});
afterEach(cleanup);

describe("the page of the shops", () => {
  it("keeps search, status and cursor in the address", async () => {
    await open({ q: "shop", status: "suspended", cursor: "c1" });
    expect(listShops).toHaveBeenCalledWith({
      query: "shop",
      ownerId: "",
      status: "suspended",
      cursor: "c1",
    });
    expect(screen.getByRole("link", { name: "Trang sau" })).toHaveAttribute(
      "href",
      "/admin/shops?q=shop&status=suspended&cursor=c2&back=c1&page=3",
    );
    expect(screen.getByText("Hà Nội")).toBeInTheDocument();
    expect(screen.getByText("hàng giả")).toBeInTheDocument();
  });

  it("reads the owner and drops an unknown status", async () => {
    await open({ owner: "u-1", status: "evil" });
    expect(listShops).toHaveBeenCalledWith({
      query: "",
      ownerId: "u-1",
      status: "",
      cursor: "",
    });
  });

  it("refuses without shop.view and calls nothing", async () => {
    as("voucher.view");
    await open({});
    expect(screen.getByText("Không có quyền")).toBeInTheDocument();
    expect(listShops).not.toHaveBeenCalled();
  });

  it("shows the retry text when the list fails", async () => {
    vi.mocked(listShops).mockResolvedValue({ status: "unavailable" });
    await open({});
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Không tải được danh sách cửa hàng. Vui lòng thử lại sau.",
    );
  });
});
