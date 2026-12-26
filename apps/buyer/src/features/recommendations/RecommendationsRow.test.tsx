import { render, screen } from "@testing-library/react";
import { expect, it, vi } from "vitest";

import {
  RecommendationContext,
  getRecommendations,
} from "@/lib/gateway/recommendations";
import {
  beaconsOf,
  beginBeaconCapture,
  drain,
  endBeaconCapture,
  viewListing,
} from "@/test/listBeacons";
import { RecommendationsRow } from "./RecommendationsRow";

vi.mock("@/lib/gateway/recommendations", () => ({
  getRecommendations: vi.fn(),
  RecommendationContext: { HOMEPAGE: 1, SIMILAR_ITEMS: 2 },
}));
vi.mock("@/features/engagement/FavoriteButton", () => ({
  FavoriteButton: () => null,
}));

const answer = {
  requestId: "req-1",
  placementId: "similar_items",
  modelVersion: "m1",
};

it("similar items row from a seed listing", async () => {
  vi.mocked(getRecommendations).mockResolvedValue({
    ...answer,
    items: [viewListing("R1"), viewListing("R2")],
  });
  const { container } = render(
    await RecommendationsRow({ seedListingId: "L" }),
  );
  expect(getRecommendations).toHaveBeenCalledWith({
    seedListingId: "L",
    context: RecommendationContext.SIMILAR_ITEMS,
    limit: 10,
  });
  expect(screen.getByText("Sản phẩm tương tự")).toBeInTheDocument();
  const targets = [...container.querySelectorAll("a")].map((a) =>
    a.getAttribute("href"),
  );
  expect([...new Set(targets)]).toEqual(["/listing/R1", "/listing/R2"]);

  vi.mocked(getRecommendations).mockResolvedValue({ ...answer, items: [] });
  expect(await RecommendationsRow({ seedListingId: "L" })).toBeNull();
});

it("home row impression beacons carry the request id of the answer and placement home_feed", async () => {
  const fetchMock = beginBeaconCapture();
  try {
    vi.mocked(getRecommendations).mockResolvedValue({
      ...answer,
      placementId: "",
      items: [viewListing("H1"), viewListing("H2")],
    });
    const { container } = render(await RecommendationsRow({}));
    await drain();
    expect(getRecommendations).toHaveBeenLastCalledWith({
      seedListingId: undefined,
      context: RecommendationContext.HOMEPAGE,
      limit: 10,
    });
    expect(
      container
        .querySelector("[data-recs-request-id]")
        ?.getAttribute("data-recs-request-id"),
    ).toBe("req-1");
    const beacons = beaconsOf(fetchMock);
    expect(beacons.map((b) => b.listingId)).toEqual(["H1", "H2"]);
    for (const b of beacons) {
      expect(b).toMatchObject({
        type: "impression",
        impressionId: "req-1",
        placementId: "home_feed",
      });
    }
  } finally {
    endBeaconCapture();
  }
});
