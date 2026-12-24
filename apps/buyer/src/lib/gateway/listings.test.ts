import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { ListingStatus } from "@fe-platform/contract/platform/listing/v1/listing_pb";

import { makeClients } from "./client.js";
import {
  getListing,
  getListings,
  getStorefront,
  listListings,
  suggest,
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
