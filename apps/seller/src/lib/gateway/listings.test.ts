import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  ListingStatus,
  VariantOptionGroup,
} from "@fe-platform/contract/platform/listing/v1/listing_pb";

import { makeClients } from "./client.js";
import {
  type CreateListingInput,
  createListing,
  getListing,
  getListings,
  listBrands,
  listFeaturedListings,
  listMyListings,
  setFeaturedListings,
  updateListing,
} from "./listings.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stub(
  clients: Record<string, Record<string, ReturnType<typeof vi.fn>>>,
) {
  vi.mocked(makeClients).mockReturnValue(clients as never);
}

const named = (text: string) => [
  { group: "color" as const, value: "", customText: text },
];

const protoListing = {
  id: "l1",
  title: "Phone",
  description: "A phone",
  price: 5000000n,
  currency: "VND",
  status: ListingStatus.PUBLISHED,
  sellerId: "s1",
  imageKeys: ["k1"],
  categoryId: "c1",
  stock: 3,
  variants: [],
};

beforeEach(() => vi.clearAllMocks());

describe("listings gateway wrapper", () => {
  it("getListing returns null on a NotFound ConnectError", async () => {
    const getListingRpc = vi
      .fn()
      .mockRejectedValue(new ConnectError("missing", Code.NotFound));
    stub({ listing: { getListing: getListingRpc } });
    await expect(getListing("l1")).resolves.toBeNull();
  });

  it("getListing rethrows non-NotFound errors", async () => {
    const getListingRpc = vi
      .fn()
      .mockRejectedValue(new ConnectError("boom", Code.Internal));
    stub({ listing: { getListing: getListingRpc } });
    await expect(getListing("l1")).rejects.toBeInstanceOf(ConnectError);
  });

  it("createListing maps prices to bigint and throws when nothing returns", async () => {
    const input: CreateListingInput = {
      title: "Phone",
      description: "desc",
      price: 5000000.9,
      currency: "VND",
      status: "published",
      stock: 2,
      variants: [{ options: named("Red"), price: 100.7 }],
    };
    const createListingRpc = vi
      .fn()
      .mockResolvedValue({ listing: protoListing });
    stub({ listing: { createListing: createListingRpc } });

    await createListing(input);
    const arg = createListingRpc.mock.calls[0][0];
    expect(arg.listing.price).toBe(5000000n);
    expect(arg.listing.status).toBe(ListingStatus.PUBLISHED);
    expect(arg.listing.variants[0].price).toBe(100n);

    createListingRpc.mockResolvedValueOnce({});
    await expect(createListing(input)).rejects.toThrow(
      "create returned no listing",
    );
  });
});

describe("featured products of a shop", () => {
  it("listFeaturedListings keeps the order of the ids", async () => {
    const rpc = vi.fn().mockResolvedValue({ listingIds: ["a", "c", "b"] });
    stub({ listing: { listFeaturedListings: rpc } });
    expect(await listFeaturedListings("shop-1")).toEqual(["a", "c", "b"]);
    expect(rpc).toHaveBeenCalledWith({ shopId: "shop-1" });
  });

  it("setFeaturedListings sends the ids in order", async () => {
    const rpc = vi.fn().mockResolvedValue({ listingIds: ["b", "a"] });
    stub({ listing: { setFeaturedListings: rpc } });
    expect(await setFeaturedListings("shop-1", ["b", "a"])).toEqual(["b", "a"]);
    expect(rpc).toHaveBeenCalledWith({
      shopId: "shop-1",
      listingIds: ["b", "a"],
    });
  });
});

describe("listings moderation mapping", () => {
  it.each(["pending_review", "banned", "held"])(
    "Moderation UI: Screen flags never reach a seller surface - statusFromLabel never emits a moderation state for %s",
    async (label) => {
      const create = vi.fn().mockResolvedValue({ listing: protoListing });
      stub({ listing: { createListing: create } });
      await createListing({
        title: "t",
        description: "d",
        price: 1,
        currency: "VND",
        status: label,
      });
      expect(create.mock.calls[0]?.[0].listing.status).toBe(
        ListingStatus.DRAFT,
      );
    },
  );

  it("Moderation UI: Screen flags never reach a seller surface - published still emits PUBLISHED", async () => {
    const create = vi.fn().mockResolvedValue({ listing: protoListing });
    stub({ listing: { createListing: create } });
    await createListing({
      title: "t",
      description: "d",
      price: 1,
      currency: "VND",
      status: "published",
    });
    expect(create.mock.calls[0]?.[0].listing.status).toBe(
      ListingStatus.PUBLISHED,
    );
  });
});

describe("Seller shop UI: listMyListings filters", () => {
  it("Seller shop UI: search runs on the server with the typed query - statuses and query reach the RPC", async () => {
    const rpc = vi.fn().mockResolvedValue({
      listings: [protoListing],
      page: { nextCursor: "", total: 1n },
    });
    stub({ listing: { listMyListings: rpc } });
    await listMyListings({
      statuses: [ListingStatus.PUBLISHED],
      query: "áo",
      pageSize: 20,
    });
    expect(rpc).toHaveBeenCalledTimes(1);
    expect(rpc).toHaveBeenCalledWith({
      page: { cursor: "", pageSize: 20 },
      statuses: [ListingStatus.PUBLISHED],
      query: "áo",
    });
  });

  it("Seller shop UI: search runs on the server with the typed query - no filter by default", async () => {
    const rpc = vi.fn().mockResolvedValue({
      listings: [],
      page: { nextCursor: "", total: 0n },
    });
    stub({ listing: { listMyListings: rpc } });
    await listMyListings();
    expect(rpc).toHaveBeenCalledWith({
      page: { cursor: "", pageSize: 20 },
      statuses: [],
      query: "",
    });
  });
});

describe("listing stock writes", () => {
  const base: CreateListingInput = {
    title: "Phone",
    description: "A phone",
    price: 5000000,
    currency: "VND",
    status: "published",
    categoryId: "c1",
  };

  it("updateListing sends a stock delta and no absolute stock", async () => {
    const rpc = vi.fn().mockResolvedValue({ listing: protoListing });
    stub({ listing: { updateListing: rpc } });

    await updateListing("l1", { ...base, stock: 99, stockDelta: 5 });
    const arg = rpc.mock.calls[0][0];
    expect(arg.stockDelta).toBe(5);
    expect(arg.listing.stock ?? 0).toBe(0);

    await updateListing("l1", { ...base, stock: 99, stockDelta: 0 });
    const noop = rpc.mock.calls[1][0];
    expect(noop.stockDelta ?? 0).toBe(0);
    expect(noop.listing.stock ?? 0).toBe(0);
  });

  it("updateListing sends variant deltas only for existing variants", async () => {
    const rpc = vi.fn().mockResolvedValue({ listing: protoListing });
    stub({ listing: { updateListing: rpc } });

    await updateListing("l1", {
      ...base,
      variants: [
        { id: "v1", options: named("Red"), stock: 40 },
        { id: "v2", options: named("Blue"), stock: 7 },
        { options: named("Green"), stock: 12 },
      ],
      variantStockDeltas: [
        { variantId: "v1", delta: -3 },
        { variantId: "v2", delta: 0 },
      ],
    });
    const arg = rpc.mock.calls[0][0];
    expect(arg.variantStockDeltas).toEqual([{ variantId: "v1", delta: -3 }]);
    const sent = arg.listing.variants;
    expect(sent[0]).toMatchObject({ id: "v1" });
    expect(sent[0].stock ?? 0).toBe(0);
    expect(sent[1].stock ?? 0).toBe(0);
    expect(sent[2]).toMatchObject({ id: "", stock: 12 });
  });

  it("sends variant options and no name", async () => {
    const createListingRpc = vi
      .fn()
      .mockResolvedValue({ listing: protoListing });
    const updateListingRpc = vi
      .fn()
      .mockResolvedValue({ listing: protoListing });
    stub({
      listing: {
        createListing: createListingRpc,
        updateListing: updateListingRpc,
      },
    });
    const variants = [
      {
        options: [
          { group: "color" as const, value: "do", customText: "" },
          { group: "size" as const, value: "", customText: " 256GB " },
        ],
      },
    ];
    await createListing({ ...base, variants });
    await updateListing("l1", { ...base, variants });
    for (const rpc of [createListingRpc, updateListingRpc]) {
      const [variant] = rpc.mock.calls[0][0].listing.variants;
      expect(variant).not.toHaveProperty("name");
      expect(variant.options).toEqual([
        {
          group: VariantOptionGroup.COLOR,
          choice: { case: "value", value: "do" },
        },
        {
          group: VariantOptionGroup.SIZE,
          choice: { case: "customText", value: "256GB" },
        },
      ]);
    }
  });

  it("createListing sends initial stock", async () => {
    const rpc = vi.fn().mockResolvedValue({ listing: protoListing });
    stub({ listing: { createListing: rpc } });

    await createListing({
      ...base,
      stock: 8,
      variants: [{ options: named("Red"), stock: 4 }],
    });
    const arg = rpc.mock.calls[0][0];
    expect(arg.listing.stock).toBe(8);
    expect(arg.listing.variants[0].stock).toBe(4);
  });
});

describe("getListings", () => {
  const batchOf = () =>
    vi.fn(async ({ ids }: { ids: string[] }) => ({
      listings: ids
        .filter((id) => id !== "gone")
        .map((id) => ({ ...protoListing, id })),
    }));

  it("getListings makes no call without ids", async () => {
    const batchGetListings = batchOf();
    stub({ listing: { batchGetListings } });
    await expect(getListings([])).resolves.toEqual(new Map());
    await expect(getListings([""])).resolves.toEqual(new Map());
    expect(batchGetListings).not.toHaveBeenCalled();
  });

  it("getListings sends each id once and splits 101 ids into two calls", async () => {
    const batchGetListings = batchOf();
    stub({ listing: { batchGetListings } });
    const ids = Array.from({ length: 101 }, (_, i) => `l${i}`);
    const found = await getListings(["l0", ...ids, "l100"]);
    expect(batchGetListings.mock.calls.map(([req]) => req.ids)).toEqual([
      ids.slice(0, 100),
      ids.slice(100),
    ]);
    expect(found.size).toBe(101);
    expect(found.get("l100")).toMatchObject({ id: "l100", price: 5000000 });
  });

  it("getListings leaves out missing listings and reads as a guest when the session is stale", async () => {
    stub({ listing: { batchGetListings: batchOf() } });
    const found = await getListings(["a", "gone"]);
    expect([...found.keys()]).toEqual(["a"]);
    expect(makeClients).toHaveBeenCalledWith("test-token", {
      anonymousFallback: true,
    });
  });

  it("getListings lets a failure propagate", async () => {
    const batchGetListings = vi
      .fn()
      .mockRejectedValue(new ConnectError("down", Code.Unavailable));
    stub({ listing: { batchGetListings } });
    await expect(getListings(["a"])).rejects.toBeInstanceOf(ConnectError);
  });
});

describe("listing attributes", () => {
  const input = {
    title: "Phone",
    description: "",
    price: 1,
    currency: "VND",
    status: "published",
    brandCode: "SONY",
    brandOther: "",
    originCountry: "JP",
    weightGrams: 250,
  };

  it.each([
    ["createListing", (client: typeof input) => createListing(client)],
    ["updateListing", (client: typeof input) => updateListing("l1", client)],
  ])("%s sends brand, origin and weight", async (rpc, call) => {
    const send = vi.fn().mockResolvedValue({ listing: protoListing });
    stub({ listing: { [rpc]: send } });
    await call(input);
    expect(send.mock.calls[0][0].listing).toMatchObject({
      brandCode: "SONY",
      brandOther: "",
      originCountry: "JP",
      weightGrams: 250,
    });
  });

  it("maps the attributes of a listing and lists the brands", async () => {
    stub({
      listing: {
        getListing: vi.fn().mockResolvedValue({
          listing: {
            ...protoListing,
            brandCode: "SONY",
            brandOther: "",
            originCountry: "JP",
            weightGrams: 250,
          },
        }),
        listBrands: vi
          .fn()
          .mockResolvedValue({ brands: [{ code: "SONY", name: "Sony" }] }),
      },
    });
    await expect(getListing("l1")).resolves.toMatchObject({
      brandCode: "SONY",
      originCountry: "JP",
      weightGrams: 250,
    });
    await expect(listBrands()).resolves.toEqual([
      { code: "SONY", name: "Sony" },
    ]);
  });
});
