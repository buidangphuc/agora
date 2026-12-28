import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client.js";
import {
  followSeller,
  isFollowing,
  listFollowedSellers,
  unfollowSeller,
} from "./engagement.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stubEngagement(
  rpcs: Record<string, ReturnType<typeof vi.fn>>,
  batchGetShops: ReturnType<typeof vi.fn> = vi
    .fn()
    .mockResolvedValue({ shops: [] }),
) {
  const engagement = {
    followSeller: vi.fn().mockResolvedValue({}),
    unfollowSeller: vi.fn().mockResolvedValue({}),
    isFollowing: vi.fn(),
    listFollowedSellers: vi.fn(),
    ...rpcs,
  };
  vi.mocked(makeClients).mockReturnValue({
    engagement,
    shop: { batchGetShops },
  } as never);
  return Object.assign(engagement, { batchGetShops });
}

beforeEach(() => vi.clearAllMocks());

describe("follow-seller gateway wrappers", () => {
  it("followSeller forwards the sellerId", async () => {
    const engagement = stubEngagement({});
    await followSeller("s1");
    expect(engagement.followSeller).toHaveBeenCalledWith({ sellerId: "s1" });
  });

  it("unfollowSeller forwards the sellerId", async () => {
    const engagement = stubEngagement({});
    await unfollowSeller("s1");
    expect(engagement.unfollowSeller).toHaveBeenCalledWith({ sellerId: "s1" });
  });

  it("isFollowing returns the flag and defaults to false on error", async () => {
    stubEngagement({
      isFollowing: vi.fn().mockResolvedValue({ following: true }),
    });
    await expect(isFollowing("s1")).resolves.toBe(true);

    stubEngagement({
      isFollowing: vi.fn().mockRejectedValue(new Error("anon")),
    });
    await expect(isFollowing("s1")).resolves.toBe(false);
  });

  it("listFollowedSellers resolves names with one batch call", async () => {
    const e = stubEngagement(
      {
        listFollowedSellers: vi
          .fn()
          .mockResolvedValue({ sellerIds: ["a", "b", "c"] }),
      },
      vi.fn().mockResolvedValue({
        shops: [
          { shopId: "sh-a", ownerId: "a", name: "Shop Alpha" },
          { shopId: "sh-c", ownerId: "c", name: "Shop Gamma" },
        ],
      }),
    );
    await expect(listFollowedSellers()).resolves.toEqual([
      { sellerId: "a", displayName: "Shop Alpha", shopId: "sh-a" },
      { sellerId: "b", displayName: "" },
      { sellerId: "c", displayName: "Shop Gamma", shopId: "sh-c" },
    ]);
    expect(e.listFollowedSellers).toHaveBeenCalledTimes(1);
    expect(e.batchGetShops).toHaveBeenCalledTimes(1);
  });

  it("listFollowedSellers survives a failed name lookup and normalizes errors to []", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    stubEngagement(
      { listFollowedSellers: vi.fn().mockResolvedValue({ sellerIds: ["a"] }) },
      vi.fn().mockRejectedValue(new Error("x")),
    );
    await expect(listFollowedSellers()).resolves.toEqual([
      { sellerId: "a", displayName: "" },
    ]);

    stubEngagement({
      listFollowedSellers: vi.fn().mockRejectedValue(new Error("x")),
    });
    await expect(listFollowedSellers()).resolves.toEqual([]);
  });
});
