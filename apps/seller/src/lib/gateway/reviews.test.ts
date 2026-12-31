import { Timestamp } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { makeClients } from "./client.js";
import { listListingReviews, replyToReview } from "./reviews.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

function stub(engagement: Record<string, ReturnType<typeof vi.fn>>) {
  vi.mocked(makeClients).mockReturnValue({ engagement } as never);
  return engagement;
}

const at = Timestamp.fromDate(new Date("2026-12-01T03:00:00Z"));

beforeEach(() => vi.clearAllMocks());

describe("listListingReviews", () => {
  it("reads one page and maps the reply", async () => {
    const engagement = stub({
      listReviews: vi.fn().mockResolvedValue({
        reviews: [
          {
            id: "r1",
            userId: "u-secret",
            orderId: "o-secret",
            userName: "",
            rating: 2,
            comment: "Hàng kém",
            createdAt: at,
            reply: { body: "Cảm ơn", createdAt: at },
          },
        ],
        page: { total: 11n },
      }),
    });
    const res = await listListingReviews("l-1", 2);
    expect(engagement.listReviews).toHaveBeenCalledWith({
      listingId: "l-1",
      page: { cursor: "10", pageSize: 10 },
    });
    expect(res).toEqual({
      reviews: [
        {
          id: "r1",
          author: "Người mua",
          rating: 2,
          comment: "Hàng kém",
          createdAt: "1/12/2026",
          reply: { body: "Cảm ơn", createdAt: "1/12/2026" },
        },
      ],
      total: 11,
      page: 2,
    });
  });

  it("serves the last page when the asked page is past the end", async () => {
    const engagement = stub({
      listReviews: vi
        .fn()
        .mockResolvedValue({ reviews: [], page: { total: 11n } }),
    });
    expect((await listListingReviews("l-1", 9))?.page).toBe(2);
    expect(engagement.listReviews).toHaveBeenCalledTimes(2);
  });

  it("answers null when the reviews cannot be read", async () => {
    stub({ listReviews: vi.fn().mockRejectedValue(new Error("down")) });
    expect(await listListingReviews("l-1", 1)).toBeNull();
  });
});

describe("replyToReview", () => {
  it("sends the review and the body as the caller", async () => {
    const engagement = stub({ replyToReview: vi.fn().mockResolvedValue({}) });
    await replyToReview("r1", "Cảm ơn");
    expect(makeClients).toHaveBeenCalledWith("test-token");
    expect(engagement.replyToReview).toHaveBeenCalledWith({
      reviewId: "r1",
      body: "Cảm ơn",
    });
  });
});

describe("erased review author", () => {
  it("is named as deleted", async () => {
    stub({
      listReviews: vi.fn().mockResolvedValue({
        reviews: [
          {
            id: "r1",
            userName: "",
            authorErased: true,
            rating: 5,
            comment: "",
          },
        ],
        page: { total: 1n },
      }),
    });
    const res = await listListingReviews("l-1", 1);
    expect(res?.reviews[0]?.author).toBe("Người dùng đã xóa");
  });
});
