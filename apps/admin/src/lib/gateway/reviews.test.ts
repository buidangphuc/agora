import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";

import { makeClients } from "./client.js";
import {
  hideReview,
  listHiddenReviews,
  listReviews,
  unhideReview,
} from "./reviews.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

function stub(engagement: Record<string, ReturnType<typeof vi.fn>>) {
  vi.mocked(makeClients).mockReturnValue({ engagement } as never);
  return engagement;
}

const review = (over = {}) => ({
  id: "r1",
  listingId: "l-1",
  userId: "u-secret",
  userName: "Lan",
  orderId: "o-secret",
  rating: 2,
  comment: "Hàng kém",
  createdAt: Timestamp.fromDate(new Date("2026-12-01T17:30:00Z")),
  mediaUrls: [],
  helpfulCount: 3n,
  verifiedPurchase: true,
  ...over,
});

const ERR_CODES = [
  [Code.Unauthenticated, "unauthenticated"],
  [Code.PermissionDenied, "forbidden"],
  [Code.NotFound, "not_found"],
  [Code.InvalidArgument, "invalid"],
  [Code.Unavailable, "unavailable"],
  [Code.DeadlineExceeded, "unavailable"],
  [Code.Internal, "unavailable"],
] as const;

beforeEach(() => vi.clearAllMocks());

describe("listReviews", () => {
  it("asks for the 20 reviews of the page", async () => {
    const engagement = stub({
      listReviews: vi
        .fn()
        .mockResolvedValue({ reviews: [review()], page: { total: 45n } }),
    });
    expect(await listReviews("l-1", 2, 3)).toEqual({
      status: "ok",
      items: [
        {
          id: "r1",
          author: "Lan",
          rating: 2,
          comment: "Hàng kém",
          photos: [],
          verified: true,
          createdAt: "2026-12-01T17:30:00.000Z",
        },
      ],
      total: 45,
      page: 3,
    });
    expect(makeClients).toHaveBeenCalledWith("test-token");
    expect(engagement.listReviews).toHaveBeenCalledTimes(1);
    expect(engagement.listReviews).toHaveBeenCalledWith(
      {
        listingId: "l-1",
        ratingFilter: 2,
        page: { cursor: "40", pageSize: 20 },
      },
      { timeoutMs: 5000 },
    );
  });

  it("reads the last page when the asked page is past the end", async () => {
    const engagement = stub({
      listReviews: vi
        .fn()
        .mockResolvedValueOnce({ reviews: [], page: { total: 40n } })
        .mockResolvedValueOnce({ reviews: [review()], page: { total: 40n } }),
    });
    const res = await listReviews("l-1", 0, 3);
    expect(res).toMatchObject({ status: "ok", page: 2, total: 40 });
    expect(
      engagement.listReviews.mock.calls.map(([req]) => req.page.cursor),
    ).toEqual(["40", "20"]);
  });

  it("answers an empty first page for a listing without reviews", async () => {
    const engagement = stub({
      listReviews: vi.fn().mockResolvedValue({ reviews: [] }),
    });
    expect(await listReviews("l-1", 0, 1)).toEqual({
      status: "ok",
      items: [],
      total: 0,
      page: 1,
    });
    expect(engagement.listReviews).toHaveBeenCalledTimes(1);
  });

  it("lists reviews with photos on Node 20, which has no URL.parse", async () => {
    Object.defineProperty(URL, "parse", {
      value: undefined,
      configurable: true,
    });
    onTestFinished(() => {
      Reflect.deleteProperty(URL, "parse");
    });
    stub({
      listReviews: vi.fn().mockResolvedValue({
        reviews: [
          review({ mediaUrls: ["https://cdn.test/a.jpg", "not an address"] }),
        ],
        page: { total: 1n },
      }),
    });
    expect(await listReviews("l-1", 0, 1)).toMatchObject({
      status: "ok",
      items: [{ photos: ["https://cdn.test/a.jpg"] }],
    });
  });

  it("leaves out the reviewer id, the order id and unsafe photo addresses", async () => {
    stub({
      listReviews: vi.fn().mockResolvedValue({
        reviews: [
          review({
            userName: "",
            mediaUrls: [
              "https://media.test/a.png",
              "http://media.test/b.png",
              "javascript:alert(1)",
              "not a url",
            ],
          }),
        ],
        page: { total: 1n },
      }),
    });
    const res = await listReviews("l-1", 0, 1);
    expect(JSON.stringify(res)).not.toContain("secret");
    expect(res).toMatchObject({
      items: [
        {
          author: "Người mua",
          photos: ["https://media.test/a.png", "http://media.test/b.png"],
        },
      ],
    });
  });

  it.each(ERR_CODES)("maps a failed list (%s) to %s", async (code, status) => {
    stub({
      listReviews: vi
        .fn()
        .mockRejectedValue(new ConnectError("10.0.0.7:5432", code)),
    });
    expect(await listReviews("l-1", 0, 1)).toEqual({ status });
  });
});

describe("hideReview", () => {
  it("sends one call with the review and the reason", async () => {
    const engagement = stub({ hideReview: vi.fn().mockResolvedValue({}) });
    expect(await hideReview("r1", 1, "Spam quảng cáo")).toBe("ok");
    expect(engagement.hideReview).toHaveBeenCalledTimes(1);
    expect(engagement.hideReview).toHaveBeenCalledWith(
      { reviewId: "r1", reasonCode: 1, reason: "Spam quảng cáo" },
      { timeoutMs: 5000 },
    );
  });

  it.each(ERR_CODES)("maps a failed hide (%s) to %s", async (code, status) => {
    stub({
      hideReview: vi.fn().mockRejectedValue(new ConnectError("pg-1", code)),
    });
    expect(await hideReview("r1", 1, "x")).toBe(status);
  });

  it("maps a failure without a code to unavailable", async () => {
    stub({ hideReview: vi.fn().mockRejectedValue(new Error("boom")) });
    expect(await hideReview("r1", 1, "x")).toBe("unavailable");
  });
});

describe("listHiddenReviews", () => {
  it("asks for the page and maps the time and the reason", async () => {
    const engagement = stub({
      listHiddenReviews: vi.fn().mockResolvedValue({
        reviews: [
          {
            review: review(),
            hiddenAt: Timestamp.fromDate(new Date("2026-12-25T03:00:00Z")),
            reason: "Spam quảng cáo",
          },
        ],
        page: { total: 21n },
      }),
    });
    const res = await listHiddenReviews("l-1", 2);
    expect(engagement.listHiddenReviews).toHaveBeenCalledWith(
      { listingId: "l-1", page: { cursor: "20", pageSize: 20 } },
      { timeoutMs: 5000 },
    );
    expect(res).toMatchObject({
      status: "ok",
      page: 2,
      total: 21,
      items: [
        {
          id: "r1",
          hiddenAt: "2026-12-25T03:00:00.000Z",
          hideReason: "Spam quảng cáo",
        },
      ],
    });
    expect(JSON.stringify(res)).not.toContain("secret");
  });

  it("maps a refused list", async () => {
    stub({
      listHiddenReviews: vi
        .fn()
        .mockRejectedValue(new ConnectError("no", Code.PermissionDenied)),
    });
    expect(await listHiddenReviews("l-1", 1)).toEqual({ status: "forbidden" });
  });
});

describe("unhideReview", () => {
  it("sends one call with the review and the reason", async () => {
    const engagement = stub({ unhideReview: vi.fn().mockResolvedValue({}) });
    expect(await unhideReview("r1", 1, "Ẩn nhầm")).toBe("ok");
    expect(engagement.unhideReview).toHaveBeenCalledWith(
      { reviewId: "r1", reasonCode: 1, reason: "Ẩn nhầm" },
      { timeoutMs: 5000 },
    );
  });

  it("maps a failed unhide", async () => {
    stub({
      unhideReview: vi
        .fn()
        .mockRejectedValue(new ConnectError("pg-1", Code.NotFound)),
    });
    expect(await unhideReview("r1", 1, "x")).toBe("not_found");
  });
});

describe("erased review author", () => {
  it("is named as deleted", async () => {
    vi.mocked(makeClients).mockReturnValue({
      engagement: {
        listReviews: vi.fn().mockResolvedValue({
          reviews: [review({ userName: "", authorErased: true })],
          page: { total: 1n },
        }),
      },
    } as never);
    expect(await listReviews("l-1", 0, 1)).toMatchObject({
      items: [{ author: "Người dùng đã xóa" }],
    });
  });
});
