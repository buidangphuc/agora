import { revalidatePath } from "next/cache";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  addFavorite,
  createCollection,
  listFavoriteIds,
  removeFavorite,
} from "@/lib/gateway/engagement";

import {
  addFavoriteAction,
  createCollectionResultAction,
  removeFavoriteAction,
  savedListingIdsAction,
} from "./actions";

vi.mock("@/lib/gateway/engagement", () => ({
  addFavorite: vi.fn(),
  removeFavorite: vi.fn(),
  createCollection: vi.fn(),
  listFavoriteIds: vi.fn(),
}));

const GENERIC = "Có lỗi xảy ra. Vui lòng tải lại trang và thử lại.";

beforeEach(() => vi.clearAllMocks());

describe("engagement actions", () => {
  it("addFavoriteAction favorites the listing and revalidates both paths", async () => {
    vi.mocked(addFavorite).mockResolvedValue(undefined);
    await addFavoriteAction("l1");
    expect(addFavorite).toHaveBeenCalledWith("l1");
    expect(revalidatePath).toHaveBeenCalledWith("/listing/l1");
    expect(revalidatePath).toHaveBeenCalledWith("/favorites");
  });

  it("removeFavoriteAction unfavorites the listing", async () => {
    vi.mocked(removeFavorite).mockResolvedValue(undefined);
    await removeFavoriteAction("l1");
    expect(removeFavorite).toHaveBeenCalledWith("l1");
    expect(revalidatePath).toHaveBeenCalledWith("/listing/l1");
  });

  it("propagates a gateway error (no local catch)", async () => {
    vi.mocked(addFavorite).mockRejectedValue(new Error("401"));
    await expect(addFavoriteAction("l1")).rejects.toThrow("401");
  });
});

describe("createCollectionResultAction", () => {
  it("creates the collection, revalidates /favorites and returns it as data", async () => {
    const collection = { id: "c1", name: "Mua sau", itemCount: 0 } as never;
    vi.mocked(createCollection).mockResolvedValue(collection);
    await expect(createCollectionResultAction("  Mua sau ")).resolves.toEqual({
      ok: true,
      data: collection,
    });
    expect(createCollection).toHaveBeenCalledWith("Mua sau");
    expect(revalidatePath).toHaveBeenCalledWith("/favorites");
  });

  it("rejects an empty name without calling the gateway", async () => {
    const res = await createCollectionResultAction("   ");
    expect(res.ok).toBe(false);
    expect(createCollection).not.toHaveBeenCalled();
  });

  it("resolves with { ok: false, error } when the gateway throws", async () => {
    vi.mocked(createCollection).mockRejectedValue(new Error("quota"));
    await expect(createCollectionResultAction("x")).resolves.toEqual({
      ok: false,
      error: GENERIC,
    });
  });
});

describe("savedListingIdsAction", () => {
  const pageOf = (prefix: string, nextCursor: string) => ({
    ids: Array.from({ length: 100 }, (_, i) => `${prefix}-${i}`),
    nextCursor,
    total: 900,
  });

  it("walks the cursor in pages of 100 until the last one", async () => {
    vi.mocked(listFavoriteIds)
      .mockResolvedValueOnce(pageOf("a", "c1"))
      .mockResolvedValueOnce({ ids: ["z"], nextCursor: "", total: 101 });
    const ids = await savedListingIdsAction();
    expect(ids).toHaveLength(101);
    expect(listFavoriteIds).toHaveBeenNthCalledWith(1, "", 100);
    expect(listFavoriteIds).toHaveBeenNthCalledWith(2, "c1", 100);
    expect(listFavoriteIds).toHaveBeenCalledTimes(2);
  });

  it("stops at 500 ids", async () => {
    vi.mocked(listFavoriteIds).mockResolvedValue(pageOf("a", "more"));
    expect(await savedListingIdsAction()).toHaveLength(500);
    expect(listFavoriteIds).toHaveBeenCalledTimes(5);
  });
});
