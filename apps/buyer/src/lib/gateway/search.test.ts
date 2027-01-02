import { beforeEach, describe, expect, it, vi } from "vitest";

import { SortBy } from "@fe-platform/contract/platform/search/v1/search_pb";

import { makeClients } from "./client.js";
import { getListing, getListings } from "./listings.js";
import { SEARCH_MAX_PAGE, searchListings } from "./search.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "t"),
  SESSION_COOKIE: "session",
}));
vi.mock("./listings.js", () => ({
  getListing: vi.fn(),
  getListings: vi.fn(),
}));

const rpc = vi.fn();

function pageOf(n: number, nextCursor: string, total = 60n) {
  return {
    hits: [{ listingId: `p${n}-a` }, { listingId: `p${n}-b` }],
    page: { nextCursor, total },
    facets: undefined,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({
    search: { searchListings: rpc },
  } as never);
  vi.mocked(getListings).mockImplementation(
    async (ids) =>
      new Map(
        [...ids].map((id) => [id, { id, title: id, status: "published" }]),
      ) as never,
  );
});

describe("searchListings cards", () => {
  const hitIds = Array.from({ length: 24 }, (_, i) => `h${23 - i}`);
  const hits = hitIds.map((listingId) => ({ listingId }));

  it("reads the cards of a page of 24 hits with one batch call", async () => {
    rpc.mockResolvedValueOnce({ ...pageOf(1, ""), hits });
    vi.mocked(getListings).mockResolvedValue(
      new Map(
        [...hitIds]
          .sort()
          .filter((id) => id !== "h7")
          .map((id) => [id, { id, status: "published" }]),
      ) as never,
    );
    const res = await searchListings("ao");
    expect(getListings).toHaveBeenCalledTimes(1);
    expect(getListings).toHaveBeenCalledWith(hitIds);
    expect(getListing).not.toHaveBeenCalled();
    expect(res.items.map((l) => l.id)).toEqual(
      hitIds.filter((id) => id !== "h7"),
    );
  });

  it("drops a hit that is no longer published", async () => {
    rpc.mockResolvedValueOnce(pageOf(1, ""));
    vi.mocked(getListings).mockResolvedValue(
      new Map([
        ["p1-a", { id: "p1-a", status: "draft" }],
        ["p1-b", { id: "p1-b", status: "published" }],
      ]) as never,
    );
    const res = await searchListings("ao");
    expect(res.items.map((l) => l.id)).toEqual(["p1-b"]);
  });
});

describe("searchListings paging", () => {
  it("returns page 1 with one call, page size 24 and the total", async () => {
    rpc.mockResolvedValueOnce(pageOf(1, "c1"));
    const res = await searchListings("ao", { sortBy: SortBy.NEWEST });
    expect(rpc).toHaveBeenCalledTimes(1);
    expect(rpc.mock.calls[0]?.[0]).toMatchObject({
      query: "ao",
      sortBy: SortBy.NEWEST,
      page: { cursor: "", pageSize: 24 },
    });
    expect(res.page).toBe(1);
    expect(res.total).toBe(60);
    expect(res.items.map((l) => l.id)).toEqual(["p1-a", "p1-b"]);
  });

  it("asks for the published listings of one seller", async () => {
    rpc.mockResolvedValueOnce(pageOf(1, ""));
    await searchListings("", { sellerId: "s1" });
    expect(rpc.mock.calls[0]?.[0]).toMatchObject({
      filters: { status: "published", seller_id: "s1" },
    });
  });

  it("requests no minimum rating when none is chosen", async () => {
    rpc
      .mockResolvedValueOnce(pageOf(1, "c1"))
      .mockResolvedValueOnce(pageOf(2, "c2"))
      .mockResolvedValueOnce(pageOf(3, ""));
    await searchListings("ao", { page: 3, categoryId: "c1" });
    expect(rpc).toHaveBeenCalledTimes(3);
    for (const call of rpc.mock.calls) {
      expect(call[0]).toMatchObject({ minRating: 0 });
    }
  });

  it("Choosing a rating filters the results by URL: sends min_rating on every page request", async () => {
    rpc
      .mockResolvedValueOnce(pageOf(1, "c1"))
      .mockResolvedValueOnce(pageOf(2, ""));
    await searchListings("ao", { page: 2, minRating: 4 });
    expect(rpc).toHaveBeenCalledTimes(2);
    for (const call of rpc.mock.calls) {
      expect(call[0]).toMatchObject({ minRating: 4 });
    }
  });

  it("walks next_cursor to page 3", async () => {
    rpc
      .mockResolvedValueOnce(pageOf(1, "c1"))
      .mockResolvedValueOnce(pageOf(2, "c2"))
      .mockResolvedValueOnce(pageOf(3, ""));
    const res = await searchListings("ao", { page: 3 });
    expect(rpc).toHaveBeenCalledTimes(3);
    expect(rpc.mock.calls[1]?.[0].page).toEqual({ cursor: "c1", pageSize: 24 });
    expect(rpc.mock.calls[2]?.[0].page).toEqual({ cursor: "c2", pageSize: 24 });
    expect(res.page).toBe(3);
    expect(res.items.map((l) => l.id)).toEqual(["p3-a", "p3-b"]);
  });

  it("returns the last existing page when the page is out of range", async () => {
    rpc
      .mockResolvedValueOnce(pageOf(1, "c1"))
      .mockResolvedValueOnce(pageOf(2, ""));
    const res = await searchListings("ao", { page: 99 });
    expect(rpc).toHaveBeenCalledTimes(2);
    expect(res.page).toBe(2);
  });

  it("caps the walk at the maximum page", async () => {
    rpc.mockImplementation(async () => pageOf(0, "more"));
    const res = await searchListings("ao", { page: 999 });
    expect(rpc).toHaveBeenCalledTimes(SEARCH_MAX_PAGE);
    expect(res.page).toBe(SEARCH_MAX_PAGE);
  });

  it("treats an invalid page as 1", async () => {
    rpc.mockResolvedValue(pageOf(1, ""));
    const res = await searchListings("ao", { page: Number.NaN });
    expect(res.page).toBe(1);
    expect(rpc).toHaveBeenCalledTimes(1);
  });

  it("derives a lower-bound total when the backend reports -1", async () => {
    rpc.mockResolvedValueOnce(pageOf(1, "c1", -1n));
    const res = await searchListings("ao");
    expect(res.total).toBe(3);
  });

  it("lets failures propagate", async () => {
    rpc.mockRejectedValueOnce(new Error("search down"));
    await expect(searchListings("ao")).rejects.toThrow("search down");
  });
});

describe("searchListings dynamic facets", () => {
  it("sends tag.* / sku.* selections as comma-joined request filters", async () => {
    rpc.mockResolvedValueOnce(pageOf(1, ""));
    await searchListings("tai nghe", {
      attrs: {
        "sku.color": ["xanh-navy", "den"],
        "tag.connectivity": ["wifi-6"],
        "sku.ram": [],
      },
    });
    expect(rpc.mock.calls[0]?.[0].filters).toEqual({
      status: "published",
      "sku.color": "xanh-navy,den",
      "tag.connectivity": "wifi-6",
    });
  });

  it("maps facets.tags and facets.skus (bigint counts) and an empty response", async () => {
    rpc.mockResolvedValueOnce({
      ...pageOf(1, ""),
      facets: {
        categories: [],
        priceRanges: [
          { key: "a", count: 1n, label: "", priceTo: 100000n },
          { key: "b", count: 2n, label: "", priceFrom: 100000n },
        ],
        ratings: [],
        sellers: [],
        brands: [],
        tags: [
          {
            group: "connectivity",
            buckets: [{ key: "wifi-6", label: "Wi-Fi 6", count: 2n }],
          },
        ],
        skus: [{ group: "color", buckets: [] }],
      },
    });
    const res = await searchListings("x");
    expect(res.facets.tags).toEqual([
      {
        group: "connectivity",
        buckets: [{ key: "wifi-6", label: "Wi-Fi 6", count: 2 }],
      },
    ]);
    expect(res.facets.priceRanges).toEqual([
      { key: "a", count: 1, from: undefined, to: 100000 },
      { key: "b", count: 2, from: 100000, to: undefined },
    ]);
    expect(res.facets.skus).toEqual([]); // an empty group is not rendered

    rpc.mockResolvedValueOnce({
      ...pageOf(1, ""),
      facets: {
        categories: [],
        priceRanges: [],
        ratings: [],
        sellers: [],
        brands: [],
        tags: [],
        skus: [],
      },
    });
    const old = await searchListings("x");
    expect(old.facets.tags).toEqual([]);
    expect(old.facets.skus).toEqual([]);
  });
});

describe("searchListings attribution", () => {
  it("[Search page beacons carry the response identity] returns requestId and modelVersion of the response", async () => {
    rpc.mockResolvedValueOnce({
      ...pageOf(1, ""),
      requestId: "a".repeat(32),
      modelVersion: "hybrid@v1",
    });
    const res = await searchListings("ao");
    expect(res.requestId).toBe("a".repeat(32));
    expect(res.modelVersion).toBe("hybrid@v1");
  });

  it("[Search page beacons carry the response identity] on a deep page the identity is that of the final response", async () => {
    rpc
      .mockResolvedValueOnce({
        ...pageOf(1, "c1"),
        requestId: "1".repeat(32),
        modelVersion: "hybrid@v1",
      })
      .mockResolvedValueOnce({
        ...pageOf(2, ""),
        requestId: "2".repeat(32),
        modelVersion: "lexical@v1",
      });
    const res = await searchListings("ao", { page: 2 });
    expect(res.requestId).toBe("2".repeat(32));
    expect(res.modelVersion).toBe("lexical@v1");
  });

  it("[A gateway response without an id still renders] missing identity yields empty strings", async () => {
    rpc.mockResolvedValueOnce(pageOf(1, ""));
    const res = await searchListings("ao");
    expect(res.requestId ?? "").toBe("");
    expect(res.modelVersion ?? "").toBe("");
    expect(res.items).toHaveLength(2);
  });
});
