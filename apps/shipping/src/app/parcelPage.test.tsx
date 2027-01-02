import { type ReactElement, Suspense } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const getParcel = vi.fn();
const getDeliveryDetails = vi.fn();
const listParcels = vi.fn();
const batchGetShops = vi.fn();
const returns = vi.fn();

vi.mock("@/lib/session", () => ({
  canEdit: async () => true,
  load: async (next: string, fn: (clients: unknown) => Promise<unknown>) => {
    returns(next);
    try {
      const value = await fn({
        logistics: { getParcel, listParcels },
        order: { getDeliveryDetails },
        shop: { batchGetShops },
      });
      return { ok: true, value };
    } catch (error) {
      const code = (error as Error).message;
      return {
        ok: false,
        code: code === "forbidden" ? code : "unavailable",
      };
    }
  },
}));
vi.mock("@/lib/provinces", () => ({ loadProvinces: async () => [] }));
vi.mock("@/features/parcels/actions", () => ({
  moveParcelAction: vi.fn(),
  moveParcelsAction: vi.fn(),
}));

import ParcelPage from "./(shipping)/parcels/[code]/page";
import ParcelsPage from "./(shipping)/parcels/page";

beforeEach(() =>
  batchGetShops.mockResolvedValue({
    shops: [{ shopId: "shop-1", name: "Tiệm Lá" }],
  }),
);
afterEach(() => vi.resetAllMocks());

const open = (query: Record<string, string> = {}) =>
  ParcelPage({
    params: Promise.resolve({ code: "CC1" }),
    searchParams: Promise.resolve(query),
  }) as Promise<
    ReactElement<{
      parcel?: { code: string; shopName: string };
      delivery?: Boundary;
      listPath: string;
    }>
  >;

const openList = (query: Record<string, string | string[]>) =>
  ParcelsPage({ searchParams: Promise.resolve(query) }) as Promise<
    ReactElement<{ rows: { shopName: string }[]; shopName?: string }>
  >;

type Block = ReactElement<
  Record<string, unknown>,
  (props: unknown) => Promise<ReactElement<{ delivery?: unknown }>>
>;
type Boundary = ReactElement<{ children: Block }>;

const addressOf = async (view: Awaited<ReturnType<typeof open>>) => {
  const block = view.props.delivery?.props.children;
  return (await block?.type(block.props))?.props.delivery;
};

const problemOf = async (view: Awaited<ReturnType<typeof open>>) => {
  const block = view.props.delivery?.props.children;
  const shown = await block?.type(block.props);
  return (shown?.props as { problem?: string } | undefined)?.problem;
};

const parcel = {
  code: "CC1",
  orderId: "order-1",
  shopId: "shop-1",
  version: 1n,
  allowedMoves: [],
};

describe("parcel page", () => {
  it("asks for the delivery details of the order of the parcel", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    getDeliveryDetails.mockResolvedValue({
      recipientName: "Lan",
      items: [],
      erased: false,
    });
    const address = await addressOf(await open());
    expect(getDeliveryDetails).toHaveBeenCalledWith({ orderId: "order-1" });
    expect(address).toMatchObject({ name: "Lan" });
  });

  it("keeps the parcel when the call fails", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    getDeliveryDetails.mockRejectedValue(new Error("audit down"));
    const view = await open();
    expect(view.props.parcel?.code).toBe("CC1");
    expect(await addressOf(view)).toBeUndefined();
  });

  it("shows the parcel before the address arrives", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    getDeliveryDetails.mockReturnValue(new Promise(() => {}));
    const view = await open();
    expect(view.props.parcel?.code).toBe("CC1");
    expect(view.props.delivery?.type).toBe(Suspense);
    expect(view.props.delivery?.key).toBe("1");
  });

  it("names the shop of the parcel", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    const view = await open();
    expect(batchGetShops.mock.calls[0]?.[0]).toEqual({ shopIds: ["shop-1"] });
    expect(view.props.parcel?.shopName).toBe("Tiệm Lá");
  });

  it("passes the refusal of the address on", async () => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    getDeliveryDetails.mockRejectedValue(new Error("forbidden"));
    expect(await problemOf(await open())).toBe("forbidden");
  });

  it.each([
    ["/parcels?state=6&cursor=c2", "/parcels?state=6&cursor=c2"],
    ["/parcels?search=CC1&state=6", "/parcels?state=6"],
    ["https://evil.example/parcels?state=6", "/parcels"],
    ["//evil.example/parcels", "/parcels"],
    ["/incidents", "/incidents"],
  ])("leads back from %s to %s", async (from, listPath) => {
    getParcel.mockResolvedValue({ parcel, events: [] });
    expect((await open({ from })).props.listPath).toBe(listPath);
  });

  it("asks for no address without a parcel", async () => {
    getParcel.mockRejectedValue(new Error("down"));
    await open();
    expect(getDeliveryDetails).not.toHaveBeenCalled();
  });
});

describe("parcel list page", () => {
  it("names the shops of the rows and of the filter", async () => {
    listParcels.mockResolvedValue({ parcels: [parcel], nextPageToken: "" });
    const view = await openList({ shop_id: "shop-1" });
    expect(view.props.rows.map((row) => row.shopName)).toEqual(["Tiệm Lá"]);
    expect(view.props.shopName).toBe("Tiệm Lá");
  });

  it("draws the rows while the shop names never answer", async () => {
    listParcels.mockResolvedValue({ parcels: [parcel], nextPageToken: "" });
    batchGetShops.mockReturnValue(new Promise(() => {}));
    const view = await openList({});
    expect(view.props.rows.map((row) => row.shopName)).toEqual(["shop-1"]);
  });

  it("returns to the same page after the sign-in", async () => {
    listParcels.mockResolvedValue({ parcels: [], nextPageToken: "" });
    await openList({ state: "6", cursor: "c5", back: ["c3", "c4"], page: "5" });
    expect(returns).toHaveBeenCalledWith(
      "/parcels?state=6&cursor=c5&back=c3&back=c4&page=5",
    );
  });

  it("returns to the first page of a list that was searched", async () => {
    listParcels.mockResolvedValue({ parcels: [], nextPageToken: "" });
    await openList({ search: "CC1", cursor: "c2", page: "2" });
    expect(returns).toHaveBeenCalledWith("/parcels");
  });
});
