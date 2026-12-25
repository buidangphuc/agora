import { render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  beaconsOf,
  beginBeaconCapture,
  drain,
  endBeaconCapture,
  listIds,
  viewListing,
} from "@/test/listBeacons";

const loadFeed = vi.hoisted(() => vi.fn());
const getRecentlyViewed = vi.hoisted(() => vi.fn());
const getListings = vi.hoisted(() => vi.fn());

const getRecommendations = vi.hoisted(() => vi.fn());

vi.mock("@/lib/gateway/recommendations", () => ({
  getRecommendations,
  RecommendationContext: { HOMEPAGE: 1, SIMILAR_ITEMS: 2 },
}));
vi.mock("./data", () => ({ loadFeed }));
vi.mock("@/features/engagement/FavoriteButton", () => ({
  FavoriteButton: () => null,
}));
vi.mock("@/lib/gateway/engagement", () => ({ getRecentlyViewed }));
vi.mock("@/lib/gateway/listings", () => ({ getListings }));

import { RecommendationsRow } from "@/features/recommendations/RecommendationsRow";
import { FeedBlock } from "./FeedBlock";
import { RecentlyViewedRow } from "./RecentlyViewedRow";

let fetchMock: ReturnType<typeof vi.fn>;
beforeEach(() => {
  fetchMock = beginBeaconCapture();
});
afterEach(endBeaconCapture);

describe("home list item list ids", () => {
  it("[Fan-out rows share a group id] FeedBlock beacons and view_item_list carry item list id home_latest, distinct from the recommendations row's home_feed", async () => {
    loadFeed.mockResolvedValue({
      items: [viewListing("a"), viewListing("b"), viewListing("c")],
      failed: false,
    });
    render(await FeedBlock());
    await drain();
    expect(beaconsOf(fetchMock)).toHaveLength(3);
    const ids = listIds(fetchMock);
    expect(ids).toEqual({ beacon: ["home_latest"], layer: ["home_latest"] });
    // RecommendationsRow defaults its placement to "home_feed"; ids must not collide.
    expect(ids.beacon).not.toContain("home_feed");
  });

  it.each(["home_feed", ""])(
    "RecommendationsRow home_feed beacons carry the response request id (served placement %j)",
    async (placementId) => {
      getRecommendations.mockResolvedValue({
        items: [viewListing("a"), viewListing("b"), viewListing("c")],
        requestId: "req-home-1",
        placementId,
        modelVersion: "m1",
      });
      render(await RecommendationsRow({}));
      await drain();
      const beacons = beaconsOf(fetchMock);
      expect(beacons.map((b) => b.listingId)).toEqual(["a", "b", "c"]);
      for (const beacon of beacons) {
        expect(beacon).toMatchObject({
          type: "impression",
          impressionId: "req-home-1",
          placementId: "home_feed",
          modelVersion: "m1",
        });
      }
      expect(listIds(fetchMock)).toEqual({
        beacon: ["home_feed"],
        layer: ["home_feed"],
      });
      expect(getRecommendations.mock.lastCall?.[0]).toMatchObject({
        context: 1,
        seedListingId: undefined,
      });
    },
  );

  it("[Fan-out rows share a group id] RecentlyViewedRow beacons and view_item_list carry item list id recently_viewed", async () => {
    getRecentlyViewed.mockResolvedValue(["a", "b"]);
    getListings.mockImplementation(
      async (ids: string[]) => new Map(ids.map((id) => [id, viewListing(id)])),
    );
    render(await RecentlyViewedRow({}));
    await drain();
    expect(beaconsOf(fetchMock)).toHaveLength(2);
    expect(listIds(fetchMock)).toEqual({
      beacon: ["recently_viewed"],
      layer: ["recently_viewed"],
    });
  });
});
