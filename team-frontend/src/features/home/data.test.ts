import { describe, expect, it, vi } from "vitest";

const listListings = vi.hoisted(() => vi.fn());

vi.mock("@/lib/gateway/listings", () => ({ listListings }));

import { loadFeed } from "./data";

describe("loadFeed", () => {
  it("reports a failed feed, not an empty one, when the gateway call rejects", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    listListings.mockRejectedValue(new Error("team-domain down"));
    await expect(loadFeed()).resolves.toEqual({ items: [], failed: true });
  });
});
