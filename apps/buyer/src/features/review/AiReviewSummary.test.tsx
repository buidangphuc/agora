import { proto3 } from "@bufbuild/protobuf";
import { ReviewSentiment } from "@fe-platform/contract/platform/ai/v1/ai_pb";
import { render, screen } from "@testing-library/react";
import { StrictMode } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { trackAiInteraction } from "@/lib/analytics/ai";
import { summarizeReviews } from "@/lib/gateway/ai";
import { AiReviewSummary, AiReviewSummaryCard } from "./AiReviewSummary";
import { makeReviews } from "./domain/reviewFixtures";

vi.mock("@/lib/gateway/ai", () => ({ summarizeReviews: vi.fn() }));
vi.mock("@/lib/analytics/ai", () => ({ trackAiInteraction: vi.fn() }));

beforeEach(() => vi.clearAllMocks());

describe("AiReviewSummary", () => {
  it("renders nothing when the summary call rejects (ai UNAVAILABLE)", async () => {
    vi.mocked(summarizeReviews).mockRejectedValue(new Error("unavailable"));
    const out = await AiReviewSummary({
      listingId: "L",
      reviewsPromise: Promise.resolve(makeReviews(3)),
    });
    expect(out).toBeNull();
  });

  it("renders nothing when ai returns no summary or the reviews fail to load", async () => {
    vi.mocked(summarizeReviews).mockResolvedValue(null);
    expect(
      await AiReviewSummary({
        listingId: "L",
        reviewsPromise: Promise.resolve([]),
      }),
    ).toBeNull();
    expect(
      await AiReviewSummary({
        listingId: "L",
        reviewsPromise: Promise.reject(new Error("boom")),
      }),
    ).toBeNull();
  });

  it("sends the shared reviews to the summary call and renders the card", async () => {
    vi.mocked(summarizeReviews).mockResolvedValue({
      summary: "Khách hài lòng.",
      pros: ["Giá tốt"],
      cons: ["Giao chậm"],
      sentiment: ReviewSentiment.POSITIVE,
    });
    const reviews = makeReviews(2);
    render(
      await AiReviewSummary({
        listingId: "L",
        reviewsPromise: Promise.resolve(reviews),
      }),
    );
    expect(summarizeReviews).toHaveBeenCalledWith("L", [
      { rating: reviews[0].rating, comment: reviews[0].comment },
      { rating: reviews[1].rating, comment: reviews[1].comment },
    ]);
    expect(screen.getByText("Tóm tắt đánh giá bằng AI")).toBeInTheDocument();
    expect(screen.getByText("Khách hài lòng.")).toBeInTheDocument();
    expect(screen.getByText("• Giá tốt")).toBeInTheDocument();
    expect(screen.getByText("• Giao chậm")).toBeInTheDocument();
  });
});

describe("AiReviewSummary sentiment", () => {
  const shown = (sentiment: number) => {
    const { container, unmount } = render(
      <AiReviewSummaryCard
        summary={{ summary: "", pros: [], cons: [], sentiment }}
      />,
    );
    const tag = container.querySelector("h3 span + span");
    const result = { text: tag?.textContent, tone: tag?.className };
    unmount();
    return result;
  };

  it("has a Vietnamese label for every value of the contract", () => {
    const values = proto3
      .getEnumType(ReviewSentiment)
      .values.filter((v) => v.no !== 0);
    expect(
      Object.fromEntries(values.map((v) => [v.localName, shown(v.no).text])),
    ).toEqual({
      POSITIVE: "Tích cực",
      MIXED: "Trái chiều",
      NEUTRAL: "Trung lập",
      NEGATIVE: "Tiêu cực",
    });
    expect(new Set(values.map((v) => shown(v.no).tone)).size).toBe(
      values.length,
    );
  });

  it("shows no label without a sentiment or for a value it does not know", () => {
    expect(shown(ReviewSentiment.UNSPECIFIED).text).toBeUndefined();
    expect(shown(99).text).toBeUndefined();
  });
});

describe("AiReviewSummary ai_interaction", () => {
  const summary = {
    summary: "Khách hài lòng.",
    pros: ["Giá tốt"],
    cons: [],
    sentiment: ReviewSentiment.POSITIVE,
  };

  // Scenario: The summary card reports shown once
  it("reports shown once on mount", async () => {
    vi.mocked(summarizeReviews).mockResolvedValue(summary);
    const card = await AiReviewSummary({
      listingId: "lst_4",
      reviewsPromise: Promise.resolve(makeReviews(2)),
    });
    const { rerender } = render(<StrictMode>{card}</StrictMode>);
    expect(screen.getByTestId("ai-review-summary")).toBeInTheDocument();
    rerender(<StrictMode>{card}</StrictMode>);
    rerender(<StrictMode>{card}</StrictMode>);

    expect(vi.mocked(trackAiInteraction).mock.calls).toHaveLength(1);
    expect(vi.mocked(trackAiInteraction).mock.calls[0].slice(0, 3)).toEqual([
      "review_summary",
      "shown",
      "lst_4",
    ]);
  });

  // Scenario: The review summary shown event carries the summary provenance
  it("shown carries provenance", async () => {
    vi.mocked(summarizeReviews).mockResolvedValue({
      ...summary,
      requestId: "s1",
      modelVersion: "mock:v1",
    } as never);
    const card = await AiReviewSummary({
      listingId: "lst_4",
      reviewsPromise: Promise.resolve(makeReviews(2)),
    });
    render(<StrictMode>{card}</StrictMode>);
    expect(vi.mocked(trackAiInteraction).mock.calls).toHaveLength(1);
    expect(vi.mocked(trackAiInteraction).mock.calls[0]).toEqual([
      "review_summary",
      "shown",
      "lst_4",
      { requestId: "s1", modelVersion: "mock:v1" },
    ]);
  });

  // Scenario: No summary, no event
  it("reports nothing without a summary", async () => {
    vi.mocked(summarizeReviews).mockResolvedValue(null);
    const none = await AiReviewSummary({
      listingId: "lst_4",
      reviewsPromise: Promise.resolve([]),
    });
    expect(none).toBeNull();
    render(<div>{none}</div>);

    vi.mocked(summarizeReviews).mockRejectedValue(new Error("unavailable"));
    const failed = await AiReviewSummary({
      listingId: "lst_4",
      reviewsPromise: Promise.resolve(makeReviews(1)),
    });
    render(<div>{failed}</div>);
    expect(screen.queryByTestId("ai-review-summary")).not.toBeInTheDocument();
    expect(trackAiInteraction).not.toHaveBeenCalled();
  });
});
