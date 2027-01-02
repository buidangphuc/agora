import { ParcelState } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { violations } from "@fe-platform/ui/testing/axe";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("next/navigation", () => ({
  useRouter: () => ({ refresh: vi.fn() }),
}));
vi.mock("./actions", () => ({
  moveParcelAction: vi.fn(),
  moveParcelsAction: vi.fn(),
}));

import { IncidentsView } from "./IncidentsView";
import { OverviewView } from "./OverviewView";
import { ParcelDetailView } from "./ParcelDetailView";
import { ParcelsView } from "./ParcelsView";
import { parseFilters } from "./domain/filters";
import type { ParcelRow } from "./domain/rows";

afterEach(cleanup);

const row = (code: string, state: number, moves: number[]): ParcelRow => ({
  code,
  direction: 1,
  orderId: `order-${code}`,
  shopId: "shop-1",
  shopName: "shop-1",
  state,
  version: 2,
  attempts: 1,
  fromProvince: "Hà Nội",
  toProvince: "Đà Nẵng",
  amountToCollect: 150000,
  goodsValue: 150000,
  promisedAt: "31/12/2026",
  allowedMoves: moves,
});

const failed = row("CC1", ParcelState.DELIVERY_FAILED, [
  ParcelState.OUT_FOR_DELIVERY,
  ParcelState.RETURNING,
  ParcelState.LOST,
]);
const picked = row("CC2", ParcelState.PICKED_UP, [
  ParcelState.IN_TRANSIT,
  ParcelState.LOST,
]);

const list = (props: Partial<Parameters<typeof ParcelsView>[0]> = {}) => (
  <ParcelsView
    rows={[failed, picked]}
    filters={parseFilters({})}
    params={{}}
    nextPageToken=""
    canEdit
    provinces={[{ code: 1, name: "Hà Nội" }]}
    {...props}
  />
);

describe("overview", () => {
  it("shows a number per state, 0 for a state that is not answered", async () => {
    const view = render(
      <OverviewView
        stats={{
          byState: { [ParcelState.PICKED_UP]: 4 },
          late: 2,
          stuck: 1,
          deliveredToday: 3,
        }}
      />,
    );
    const link = (name: RegExp) => screen.getByRole("link", { name });
    expect(link(/Đã lấy hàng/).textContent).toContain("4");
    expect(link(/Đã lấy hàng/).getAttribute("href")).toBe("/parcels?state=2");
    expect(link(/Thất lạc/).textContent).toContain("0");
    expect(link(/Trễ hẹn/).getAttribute("href")).toBe("/parcels?late=on");
    expect(link(/Đứng yên/).getAttribute("href")).toBe("/parcels?stuck=on");
    expect(link(/Giao hôm nay/).getAttribute("href")).toBe("/parcels?state=5");
    expect(await violations(view.container)).toEqual([]);
  });

  it("names a failed delivery in words that fit a phone card", () => {
    render(
      <OverviewView
        stats={{ byState: {}, late: 0, stuck: 0, deliveredToday: 0 }}
      />,
    );
    expect(screen.getByRole("link", { name: /Giao thất bại/ })).toBeDefined();
  });

  it("draws one card for each number", () => {
    const { container } = render(
      <OverviewView
        stats={{ byState: {}, late: 0, stuck: 0, deliveredToday: 0 }}
      />,
    );
    const items = [...container.querySelectorAll("li")];
    expect(items.length).toBeGreaterThan(5);
    for (const item of items) {
      expect(item.querySelectorAll(".shadow-card")).toHaveLength(1);
    }
  });

  it.each([
    ["forbidden", "Không có quyền"],
    ["unavailable", "Không tải được dữ liệu"],
  ] as const)("shows the %s state", async (problem, text) => {
    const view = render(<OverviewView problem={problem} />);
    expect(screen.getByRole("alert").textContent).toContain(text);
    expect(screen.queryByRole("link")).toBe(null);
    expect(await violations(view.container)).toEqual([]);
  });
});

describe("parcel list", () => {
  it("lists the parcels and offers only the moves that all selected have", async () => {
    const user = userEvent.setup();
    const view = render(list());
    expect(await violations(view.container)).toEqual([]);
    await user.click(screen.getByRole("checkbox", { name: "Chọn CC1" }));
    expect(screen.queryByRole("button", { name: "Giao lại" })).not.toBe(null);
    await user.click(screen.getByRole("checkbox", { name: "Chọn CC2" }));
    expect(screen.queryByRole("button", { name: "Giao lại" })).toBe(null);
    expect(screen.queryByRole("button", { name: "Báo thất lạc" })).not.toBe(
      null,
    );
  });

  it("has no control without shipment.edit", () => {
    render(list({ canEdit: false }));
    expect(screen.queryByRole("checkbox", { name: /Chọn/ })).toBe(null);
    expect(screen.queryByRole("button", { name: /Giao|Báo/ })).toBe(null);
  });

  it("reads a state of a newer contract as unknown", () => {
    render(list({ rows: [row("CC9", 99, [])] }));
    expect(screen.getByRole("table").textContent).toContain("Không xác định");
  });

  it("links to the next page", () => {
    render(list({ nextPageToken: "abc" }));
    expect(
      screen.getByRole("link", { name: "Trang sau" }).getAttribute("href"),
    ).toBe("/parcels?cursor=abc&page=2");
  });

  it("says when nothing matches", async () => {
    const view = render(list({ rows: [] }));
    expect(view.container.textContent).toContain("Không có kiện nào");
    expect(await violations(view.container)).toEqual([]);
  });

  it.each([
    ["forbidden", "Không có quyền"],
    ["unavailable", "Không tải được dữ liệu"],
  ] as const)("shows the %s state", (problem, text) => {
    render(list({ rows: [], problem }));
    expect(screen.getByRole("alert").textContent).toContain(text);
  });
});

describe("parcel detail", () => {
  const events = [
    {
      version: 2,
      state: ParcelState.DELIVERY_FAILED,
      reason: 1,
      note: "gọi 2 lần",
      actorId: "staff-9",
      at: "31/12/2026 10:00",
    },
  ];

  it("shows the history and one button per allowed move", async () => {
    const view = render(
      <ParcelDetailView parcel={failed} events={events} canEdit />,
    );
    const text = view.container.textContent;
    for (const part of [
      "order-CC1",
      "Giao không thành công",
      "Không liên lạc được",
      "gọi 2 lần",
      "staff-9",
    ]) {
      expect(text).toContain(part);
    }
    expect(
      screen.getAllByRole("button").map((button) => button.textContent),
    ).toEqual(["Giao lại", "Hoàn về shop", "Báo thất lạc"]);
    expect(await violations(view.container)).toEqual([]);
  });

  it("has no control without shipment.edit", () => {
    render(<ParcelDetailView parcel={failed} events={[]} canEdit={false} />);
    expect(screen.queryByRole("button")).toBe(null);
  });

  it.each([
    ["forbidden", "Không có quyền"],
    ["unavailable", "Không tải được dữ liệu"],
  ] as const)("shows the %s state", (problem, text) => {
    render(<ParcelDetailView events={[]} canEdit problem={problem} />);
    expect(screen.getByRole("alert").textContent).toContain(text);
  });
});

describe("incidents", () => {
  const stuck = row("CC3", ParcelState.IN_TRANSIT, [
    ParcelState.OUT_FOR_DELIVERY,
  ]);
  const lost = row("CC4", ParcelState.LOST, []);

  it("offers a new delivery and a return for failed parcels only", async () => {
    const view = render(
      <IncidentsView failed={[failed]} stuck={[stuck]} lost={[lost]} canEdit />,
    );
    expect(
      screen.getAllByRole("button").map((button) => button.textContent),
    ).toEqual(["Giao lại", "Hoàn về shop"]);
    expect(view.container.textContent).toContain("CC3");
    expect(view.container.textContent).toContain("CC4");
    expect(await violations(view.container)).toEqual([]);
  });

  it("has no control without shipment.edit", () => {
    render(
      <IncidentsView failed={[failed]} stuck={[]} lost={[]} canEdit={false} />,
    );
    expect(screen.queryByRole("button")).toBe(null);
  });

  it("says when there is nothing", async () => {
    const view = render(
      <IncidentsView failed={[]} stuck={[]} lost={[]} canEdit />,
    );
    expect(view.container.textContent).toContain("Không có kiện nào");
    expect(await violations(view.container)).toEqual([]);
  });

  it.each([
    ["forbidden", "Không có quyền"],
    ["unavailable", "Không tải được dữ liệu"],
  ] as const)("shows the %s state", (problem, text) => {
    render(
      <IncidentsView
        failed={[]}
        stuck={[]}
        lost={[]}
        canEdit
        problem={problem}
      />,
    );
    expect(screen.getByRole("alert").textContent).toContain(text);
  });
});

describe("an open move dialog", () => {
  const detail = (problem?: string) => (
    <ParcelDetailView
      parcel={problem ? undefined : failed}
      events={[]}
      canEdit
      problem={problem}
    />
  );
  const incidents = (problem?: string) => (
    <IncidentsView
      failed={problem ? [] : [failed]}
      stuck={[]}
      lost={[]}
      canEdit
      problem={problem}
    />
  );
  const board = (problem?: string) =>
    list({ rows: problem ? [] : [picked], problem });

  it.each([
    ["the list", board, ["Chọn CC2"]],
    ["one parcel", detail, []],
    ["the incidents", incidents, []],
  ])("stays on %s when the read fails", async (_name, page, boxes) => {
    const user = userEvent.setup();
    const view = render(page());
    for (const name of boxes) {
      await user.click(screen.getByRole("checkbox", { name }));
    }
    const move = boxes.length ? "Chuyển trung chuyển" : "Giao lại";
    await user.click(screen.getByRole("button", { name: new RegExp(move) }));
    view.rerender(page("unavailable"));
    expect(screen.getByRole("dialog")).toBeTruthy();
    expect(screen.queryByRole("table")).toBeNull();
    expect(view.container.textContent).toContain("Không tải được dữ liệu");
  });
});
