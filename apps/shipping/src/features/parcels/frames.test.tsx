import { ParcelState } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import { violations } from "@fe-platform/ui/testing/axe";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

const refresh = vi.fn();
const pathname = vi.fn(() => "/parcels");

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh }),
  usePathname: () => pathname(),
}));
vi.mock("./actions", () => ({
  moveParcelAction: vi.fn(),
  moveParcelsAction: vi.fn(),
}));
vi.mock("@/features/auth/actions", () => ({ logoutAction: vi.fn() }));

import { Shell } from "@/components/shell/Shell";

import Loading from "../../app/(shipping)/loading";
import { IncidentsView } from "./IncidentsView";
import { OverviewView } from "./OverviewView";
import { ParcelDetailView } from "./ParcelDetailView";
import { ParcelsView } from "./ParcelsView";
import { listPathFrom, parseFilters } from "./domain/filters";
import type { ParcelRow } from "./domain/rows";
import { stateMeaning } from "./domain/words";

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

const row: ParcelRow = {
  code: "CC1",
  direction: 1,
  orderId: "order-1",
  shopId: "shop-1",
  shopName: "Tiệm Lá",
  state: ParcelState.DELIVERY_FAILED,
  version: 2,
  attempts: 1,
  fromProvince: "Hà Nội",
  toProvince: "Đà Nẵng",
  amountToCollect: 150000,
  goodsValue: 150000,
  promisedAt: "31/12/2026",
  allowedMoves: [ParcelState.RETURNING],
};

const list = (
  params: Record<string, string | string[]> = {},
  nextPageToken = "",
) => (
  <ParcelsView
    rows={[row]}
    filters={parseFilters(params)}
    params={params}
    shopName={params.shop_id ? "Tiệm Lá" : undefined}
    nextPageToken={nextPageToken}
    canEdit
    provinces={[]}
  />
);

const href = (name: string) =>
  screen.getByRole("link", { name }).getAttribute("href");

describe("shell", () => {
  const shell = (folded = false) => (
    <Shell userName="An" defaultFolded={folded}>
      <p>nội dung</p>
    </Shell>
  );

  it("marks the page of the menu, also below it", () => {
    pathname.mockReturnValue("/parcels/CC1");
    render(shell());
    const menu = screen.getByRole("navigation", { name: "Chuồn Chuồn" });
    const current = within(menu)
      .getAllByRole("link")
      .filter((link) => link.getAttribute("aria-current") === "page");
    expect(current.map((link) => link.textContent)).toEqual(["Kiện hàng"]);
  });

  it("opens folded when asked and keeps a way out", async () => {
    const view = render(shell(true));
    expect(
      screen.queryByRole("button", { name: "Mở rộng menu" }),
    ).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Đăng xuất" })).not.toBeNull();
    expect(await violations(view.container)).toEqual([]);
  });
});

describe("parcel list frames", () => {
  it("stacks each row as a block on a phone", () => {
    render(list());
    expect(screen.getByRole("table").innerHTML).toContain('role="cell"');
  });

  it("pages back and to the start", () => {
    render(list({ cursor: "c3", back: ["c2"], page: "3" }, "c4"));
    expect(href("Trang đầu")).toBe("/parcels");
    expect(href("Trang trước")).toBe("/parcels?cursor=c2&page=2");
    expect(href("Trang sau")).toBe("/parcels?cursor=c4&back=c2&back=c3&page=4");
  });

  it("marks the chosen state and clears the filters", () => {
    render(list({ state: "6", late: "on", cursor: "c2", page: "2" }));
    const chosen = screen.getByRole("link", {
      name: "Giao không thành công",
    });
    expect(chosen.getAttribute("aria-current")).toBe("true");
    expect(href("Tất cả")).toBe("/parcels?late=on");
    expect(href("Xóa lọc")).toBe("/parcels");
  });

  it("offers no clearing without a filter", () => {
    render(list());
    expect(screen.queryByRole("link", { name: "Xóa lọc" })).toBeNull();
  });

  it("chooses a shop by its name and types no shop id", async () => {
    render(list());
    expect(screen.queryByRole("textbox", { name: "Mã shop" })).toBeNull();
    expect(href("Tiệm Lá")).toBe("/parcels?shop_id=shop-1");
    cleanup();
    const filtered = render(list({ shop_id: "shop-1", state: "6" }));
    expect(filtered.container.textContent).toContain("Shop: Tiệm Lá");
    expect(href("Bỏ lọc shop")).toBe("/parcels?state=6");
    expect(
      filtered.container.querySelector('input[name="shop_id"]'),
    ).not.toBeNull();
    expect(await violations(filtered.container)).toEqual([]);
  });

  it("keeps the other filters when a shop is chosen", () => {
    render(list({ state: "6", to_province: "48", cursor: "c2", page: "2" }));
    expect(href("Tiệm Lá")).toBe(
      "/parcels?state=6&to_province=48&shop_id=shop-1",
    );
  });

  it("carries the place in the list to the parcel", () => {
    render(list({ state: "6", cursor: "c2", page: "2" }));
    expect(href("CC1")).toBe(
      `/parcels/CC1?from=${encodeURIComponent("/parcels?state=6&cursor=c2&page=2")}`,
    );
  });

  it("empties the fields when the filters are cleared", async () => {
    const user = userEvent.setup();
    const view = render(list({ search: "CC1" }));
    const search = () =>
      screen.getByRole<HTMLInputElement>("textbox", {
        name: "Mã kiện hoặc mã đơn",
      });
    await user.type(search(), "x");
    view.rerender(list());
    expect(search().value).toBe("");
  });
});

describe("pages", () => {
  it("names the shop of one parcel and links back to the list", () => {
    render(<ParcelDetailView parcel={row} events={[]} canEdit />);
    expect(href("Tiệm Lá")).toBe("/parcels?shop_id=shop-1");
    expect(href("Kiện hàng")).toBe("/parcels");
  });

  it("goes back to the list that the parcel was opened from", () => {
    render(
      <ParcelDetailView
        parcel={row}
        events={[]}
        canEdit
        listPath="/parcels?state=6"
      />,
    );
    expect(href("Kiện hàng")).toBe("/parcels?state=6");
  });

  it("tones the state of one parcel", () => {
    render(<ParcelDetailView parcel={row} events={[]} canEdit={false} />);
    const shown = screen.getByText("Giao không thành công").outerHTML;
    cleanup();
    const tag = render(
      <StatusTag meaning="refused">Giao không thành công</StatusTag>,
    );
    expect(shown).toBe(tag.container.innerHTML);
  });

  it.each([
    ["overview", <OverviewView key="o" problem="unavailable" />],
    [
      "incidents",
      <IncidentsView
        key="i"
        failed={[]}
        stuck={[]}
        lost={[]}
        canEdit
        problem="unavailable"
      />,
    ],
    ["list", <ParcelsView key="l" {...list().props} problem="unavailable" />],
  ])("offers a retry of the failed read on the %s", async (_name, view) => {
    const user = userEvent.setup();
    render(view);
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it("offers no retry for a refusal", () => {
    render(<OverviewView problem="forbidden" />);
    expect(screen.queryByRole("button", { name: "Thử lại" })).toBeNull();
  });

  it("says that it loads", () => {
    render(<Loading />);
    expect(screen.queryByTestId("page-skeleton")).not.toBeNull();
  });
});

describe("state tone", () => {
  it.each([
    [ParcelState.AWAITING_PICKUP, "waiting"],
    [ParcelState.PICKED_UP, "running"],
    [ParcelState.IN_TRANSIT, "running"],
    [ParcelState.OUT_FOR_DELIVERY, "running"],
    [ParcelState.RETURNING, "running"],
    [ParcelState.DELIVERED, "done"],
    [ParcelState.RETURNED, "done"],
    [ParcelState.DELIVERY_FAILED, "refused"],
    [ParcelState.LOST, "refused"],
    [ParcelState.DAMAGED, "refused"],
    [ParcelState.CANCELLED, "stopped"],
    [99, "stopped"],
  ])("state %s is %s", (state, meaning) => {
    expect(stateMeaning(state)).toBe(meaning);
  });
});

describe("the state row on a phone", () => {
  it("keeps the clearing outside the scrolling row and the chosen state in view", () => {
    render(list({ state: "6" }));
    const nav = screen.getByRole("navigation", { name: "Trạng thái kiện" });
    const clear = screen.getByRole("link", { name: "Xóa lọc" });
    expect(nav.contains(clear)).toBe(false);
    expect(nav.parentElement?.className).toContain(
      "max-md:[&_[aria-current]]:sticky",
    );
  });
});

describe("a parcel opened on the incidents page", () => {
  it("is linked with that place", () => {
    render(<IncidentsView failed={[]} stuck={[row]} lost={[]} canEdit />);
    expect(href(row.code)).toBe("/parcels/CC1?from=%2Fincidents");
  });

  it("goes back to the incidents", () => {
    render(
      <ParcelDetailView
        parcel={row}
        events={[]}
        canEdit
        listPath={listPathFrom("/incidents")}
      />,
    );
    expect(href("Sự cố")).toBe("/incidents");
  });
});
