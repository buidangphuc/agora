import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ListingStatus } from "@/generated/platform/listing/v1/listing_pb.js";

import { makeClients } from "./client.js";
import {
  type CreateListingInput,
  createListing,
  getListing,
  getStorefront,
  listListings,
  listMyListings,
  suggest,
  updateListing,
  upsertStorefront,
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
  it("listListings maps request paging + status and view-maps results", async () => {
    const listListingsRpc = vi.fn().mockResolvedValue({
      listings: [protoListing],
      page: { nextCursor: "next", total: 42n },
    });
    stub({ listing: { listListings: listListingsRpc } });

    const page = await listListings({ status: "published", pageSize: 10 });
    expect(listListingsRpc).toHaveBeenCalledWith({
      status: "published",
      page: { cursor: "", pageSize: 10 },
    });
    expect(page.nextCursor).toBe("next");
    expect(page.total).toBe(42);
    expect(page.items[0]).toMatchObject({
      id: "l1",
      status: "published",
      price: 5000000,
      imageUrl: "http://localhost:9000/listing-images/k1",
    });
  });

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
      variants: [{ name: "Red", price: 100.7 }],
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

  it("suggest short-circuits an empty query without calling the RPC", async () => {
    const suggestRpc = vi.fn();
    stub({ search: { suggest: suggestRpc } });
    await expect(suggest("   ")).resolves.toEqual([]);
    expect(suggestRpc).not.toHaveBeenCalled();
  });
});

describe("storefront display name", () => {
  const protoStorefront = {
    sellerId: "s1",
    slug: "shop-a",
    bannerUrl: "",
    tagline: "",
    featuredListingIds: [],
    theme: "default",
    displayName: "Tiem Hoa Nho",
  };

  it("getStorefront maps displayName", async () => {
    stub({
      listing: {
        getStorefront: vi
          .fn()
          .mockResolvedValue({ storefront: protoStorefront }),
      },
    });
    const sf = await getStorefront("s1");
    expect(sf?.displayName).toBe("Tiem Hoa Nho");
  });

  it("upsertStorefront passes displayName to the RPC", async () => {
    const upsert = vi.fn().mockResolvedValue({ storefront: protoStorefront });
    stub({ listing: { upsertStorefront: upsert } });
    const sf = await upsertStorefront({
      sellerId: "s1",
      slug: "shop-a",
      displayName: "Tiem Hoa Nho",
    });
    expect(upsert.mock.calls[0]?.[0].storefront.displayName).toBe(
      "Tiem Hoa Nho",
    );
    expect(sf.displayName).toBe("Tiem Hoa Nho");
  });
});

describe("listings moderation mapping", () => {
  it.each([
    [ListingStatus.PENDING_REVIEW, "pending_review"],
    [ListingStatus.BANNED, "banned"],
    [ListingStatus.HELD, "held"],
  ])(
    "Moderation UI: Screen flags never reach a seller surface - status %s maps to %s",
    async (status, label) => {
      stub({
        listing: {
          getListing: vi
            .fn()
            .mockResolvedValue({ listing: { ...protoListing, status } }),
        },
      });
      const l = await getListing("l1");
      expect(l?.status).toBe(label);
    },
  );

  it("Moderation UI: Screen flags never reach a seller surface - seller mapping drops screen flags", async () => {
    const moderation = {
      reasonCode: "prohibited_item",
      note: "Vi pham chinh sach",
      screenFlags: ["keyword:thuoc la"],
      decidedAt: { seconds: 1700000000n, nanos: 0 },
    };
    const withFlags = {
      ...protoListing,
      status: ListingStatus.BANNED,
      moderation,
    };
    stub({
      listing: {
        listMyListings: vi.fn().mockResolvedValue({
          listings: [withFlags],
          page: { nextCursor: "", total: 1n },
        }),
        getListing: vi.fn().mockResolvedValue({ listing: withFlags }),
        listListings: vi.fn().mockResolvedValue({
          listings: [withFlags],
          page: { nextCursor: "", total: 1n },
        }),
      },
    });
    const mine = await listMyListings();
    const one = await getListing("l1");
    const browse = await listListings();
    for (const l of [mine.items[0], one, browse.items[0]]) {
      expect(l?.moderation).toMatchObject({
        reasonCode: "prohibited_item",
        note: "Vi pham chinh sach",
      });
      expect(typeof l?.moderation?.decidedAt).toBe("string");
      expect(l?.moderation?.decidedAt).not.toBe("");
      expect(l?.moderation).not.toHaveProperty("screenFlags");
      expect(JSON.stringify(l)).not.toContain("keyword:");
      expect(l).not.toHaveProperty("screenFlags");
    }
  });

  it("Moderation UI: Screen flags never reach a seller surface - listing without moderation has none", async () => {
    stub({
      listing: {
        getListing: vi.fn().mockResolvedValue({ listing: protoListing }),
      },
    });
    const l = await getListing("l1");
    expect(l?.moderation).toBeUndefined();
  });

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

  it("Seller shop UI: saving sends the full storefront once - upsertStorefront maps every branding field", async () => {
    const upsert = vi.fn().mockResolvedValue({
      storefront: {
        sellerId: "s1",
        slug: "shop-a",
        bannerUrl: "b.png",
        tagline: "Hoa",
        featuredListingIds: ["a", "c", "b"],
        theme: "dark",
        displayName: "Tiem",
      },
    });
    stub({ listing: { upsertStorefront: upsert } });
    await upsertStorefront({
      sellerId: "s1",
      slug: "shop-a",
      bannerUrl: "b.png",
      tagline: "Hoa",
      featuredListingIds: ["a", "c", "b"],
      theme: "dark",
      displayName: "Tiem",
    });
    expect(upsert).toHaveBeenCalledTimes(1);
    expect(upsert.mock.calls[0]?.[0].storefront).toEqual({
      sellerId: "s1",
      slug: "shop-a",
      bannerUrl: "b.png",
      tagline: "Hoa",
      featuredListingIds: ["a", "c", "b"],
      theme: "dark",
      displayName: "Tiem",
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
        { id: "v1", name: "Red", stock: 40 },
        { id: "v2", name: "Blue", stock: 7 },
        { name: "Green", stock: 12 },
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
    expect(sent[2]).toMatchObject({ id: "", name: "Green", stock: 12 });
  });

  it("createListing sends initial stock", async () => {
    const rpc = vi.fn().mockResolvedValue({ listing: protoListing });
    stub({ listing: { createListing: rpc } });

    await createListing({
      ...base,
      stock: 8,
      variants: [{ name: "Red", stock: 4 }],
    });
    const arg = rpc.mock.calls[0][0];
    expect(arg.listing.stock).toBe(8);
    expect(arg.listing.variants[0].stock).toBe(4);
  });
});
