import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client.js";
import {
  createReview,
  getListingRatingSummary,
  listReviews,
  listReviewsPage,
} from "./reviews.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({
  getToken: vi.fn(() => "test-token"),
  SESSION_COOKIE: "session",
}));

function stubEngagement(rpcs: Record<string, ReturnType<typeof vi.fn>>) {
  const engagement = {
    createReview: vi.fn(),
    listReviews: vi.fn(),
    getListingRatingSummary: vi.fn(),
    ...rpcs,
  };
  vi.mocked(makeClients).mockReturnValue({ engagement } as never);
  return engagement;
}

const protoReview = {
  id: "r1",
  listingId: "l1",
  userId: "u1",
  userName: "",
  orderId: "o1",
  rating: 5,
  comment: "great",
  createdAt: { seconds: 1_700_000_000 },
  mediaUrls: [],
  helpfulCount: 0n,
  verifiedPurchase: true,
};

beforeEach(() => vi.clearAllMocks());

describe("reviews gateway wrapper", () => {
  it("createReview maps args (default orderId) and view-maps the review", async () => {
    const engagement = stubEngagement({
      createReview: vi.fn().mockResolvedValue({ review: protoReview }),
    });
    const res = await createReview("l1", 5, "great");
    expect(engagement.createReview).toHaveBeenCalledWith({
      listingId: "l1",
      rating: 5,
      comment: "great",
      orderId: "",
      mediaUrls: [],
    });
    expect(res).toMatchObject({ id: "r1", userName: "Người mua", rating: 5 });
  });

  it("names an erased author as deleted", async () => {
    stubEngagement({
      createReview: vi.fn().mockResolvedValue({
        review: { ...protoReview, authorErased: true },
      }),
    });
    const res = await createReview("l1", 5, "great");
    expect(res.userName).toBe("Người dùng đã xóa");
  });

  it("maps the reply of the shop, and none when there is none", async () => {
    stubEngagement({
      listReviews: vi.fn().mockResolvedValue({
        reviews: [
          {
            ...protoReview,
            reply: { body: "Cảm ơn", createdAt: { seconds: 1_700_000_000 } },
          },
          protoReview,
        ],
      }),
    });
    const [first, second] = await listReviews("l1");
    expect(first.reply).toEqual({ body: "Cảm ơn", createdAt: first.createdAt });
    expect(second.reply).toBeUndefined();
  });

  it("createReview throws when the gateway returns no review", async () => {
    stubEngagement({ createReview: vi.fn().mockResolvedValue({}) });
    await expect(createReview("l1", 4, "ok")).rejects.toThrow(
      "create review failed",
    );
  });

  it("listReviewsPage asks the server for page N as an offset cursor", async () => {
    const engagement = stubEngagement({
      listReviews: vi
        .fn()
        .mockResolvedValue({ reviews: [protoReview], page: { total: 105n } }),
    });
    const res = await listReviewsPage("l1", { rating: 4, page: 11 });
    expect(engagement.listReviews).toHaveBeenCalledWith({
      listingId: "l1",
      ratingFilter: 4,
      page: { cursor: "100", pageSize: 10 },
    });
    expect(res).toMatchObject({ total: 105, page: 11, pages: 11 });
    expect(res.reviews).toHaveLength(1);
  });

  it("listReviewsPage re-requests the last page when the page is past the end", async () => {
    const listReviewsRpc = vi
      .fn()
      .mockResolvedValueOnce({ reviews: [], page: { total: 23n } })
      .mockResolvedValueOnce({ reviews: [protoReview], page: { total: 23n } });
    stubEngagement({ listReviews: listReviewsRpc });
    const res = await listReviewsPage("l1", { page: 99 });
    expect(listReviewsRpc).toHaveBeenLastCalledWith({
      listingId: "l1",
      ratingFilter: 0,
      page: { cursor: "20", pageSize: 10 },
    });
    expect(res).toMatchObject({ page: 3, pages: 3 });
  });

  it("listReviewsPage normalizes errors to an empty page", async () => {
    stubEngagement({ listReviews: vi.fn().mockRejectedValue(new Error("x")) });
    await expect(listReviewsPage("l1")).resolves.toEqual({
      reviews: [],
      total: 0,
      page: 1,
      pages: 1,
    });
  });

  it("listReviews asks for the server's maximum page size", async () => {
    const engagement = stubEngagement({
      listReviews: vi.fn().mockResolvedValue({ reviews: [] }),
    });
    await listReviews("l1", 4);
    expect(engagement.listReviews).toHaveBeenCalledWith({
      listingId: "l1",
      ratingFilter: 4,
      page: { pageSize: 100 },
    });
  });

  it("listReviews normalizes errors to an empty list", async () => {
    stubEngagement({ listReviews: vi.fn().mockRejectedValue(new Error("x")) });
    await expect(listReviews("l1")).resolves.toEqual([]);
  });

  it("getListingRatingSummary maps the breakdown and averages", async () => {
    const engagement = stubEngagement({
      getListingRatingSummary: vi.fn().mockResolvedValue({
        listingId: "l1",
        averageRating: 4.2,
        reviewCount: 10n,
        breakdown: { star1: 1, star2: 0, star3: 2, star4: 3, star5: 4 },
      }),
    });
    const res = await getListingRatingSummary("l1");
    expect(engagement.getListingRatingSummary).toHaveBeenCalledWith({
      listingId: "l1",
    });
    expect(res).toMatchObject({
      averageRating: 4.2,
      reviewCount: 10,
      breakdown: { star1: 1, star5: 4 },
    });
  });

  it("getListingRatingSummary falls back to a 5-star default on error", async () => {
    stubEngagement({
      getListingRatingSummary: vi.fn().mockRejectedValue(new Error("x")),
    });
    const res = await getListingRatingSummary("l1");
    expect(res).toEqual({
      listingId: "l1",
      averageRating: 5.0,
      reviewCount: 0,
      breakdown: { star1: 0, star2: 0, star3: 0, star4: 0, star5: 0 },
    });
  });
});

describe("pictures of a review", () => {
  it("shows the links of the store and not the keys", async () => {
    stubEngagement({
      listReviews: vi.fn().mockResolvedValue({
        reviews: [
          {
            ...protoReview,
            mediaUrls: ["u/k1", "u/k2"],
            mediaLinks: ["http://store.test/review-pictures/u/k1", ""],
          },
        ],
      }),
    });
    const [review] = await listReviews("l1");
    expect(review.mediaUrls).toEqual([
      "http://store.test/review-pictures/u/k1",
    ]);
  });
});
