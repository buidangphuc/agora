import { type ViewReviewSummary, summarizeReviews } from "@/lib/gateway/ai";
import type { ViewReview } from "@/lib/gateway/reviews";
import { ReviewSentiment } from "@fe-platform/contract/platform/ai/v1/ai_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Tag, type TagColor } from "@fe-platform/ui/adapters/Tag";
import { AiReviewSummaryShown } from "./AiReviewSummaryShown";

const SENTIMENT_COLORS: Partial<Record<ReviewSentiment, TagColor>> = {
  [ReviewSentiment.POSITIVE]: "success",
  [ReviewSentiment.MIXED]: "warning",
  [ReviewSentiment.NEUTRAL]: "neutral",
  [ReviewSentiment.NEGATIVE]: "danger",
};

/** The AI summary card. Presentational. */
export function AiReviewSummaryCard({
  summary,
  listingId,
}: {
  summary: ViewReviewSummary;
  listingId?: string;
}) {
  const sentimentColor = SENTIMENT_COLORS[summary.sentiment];
  return (
    <Card data-testid="ai-review-summary" padded>
      <AiReviewSummaryShown
        listingId={listingId}
        requestId={summary.requestId}
        modelVersion={summary.modelVersion}
      />
      <h3 className="flex flex-wrap items-center gap-2 text-sm font-semibold text-text-primary">
        <span>Tóm tắt đánh giá bằng AI</span>
        {sentimentColor && (
          <Tag color={sentimentColor}>
            {labelOf("reviewSentiment", ReviewSentiment[summary.sentiment])}
          </Tag>
        )}
      </h3>

      {summary.summary && (
        <p className="mt-3 text-sm leading-relaxed text-text-secondary">
          {summary.summary}
        </p>
      )}

      <div className="mt-4 grid grid-cols-1 gap-4 sm:grid-cols-2">
        {summary.pros.length > 0 && (
          <div>
            <p className="text-sm font-semibold text-accent-success-dark">
              Ưu điểm
            </p>
            <ul className="mt-1 space-y-0.5 text-sm text-text-secondary">
              {summary.pros.map((p) => (
                <li key={p}>• {p}</li>
              ))}
            </ul>
          </div>
        )}
        {summary.cons.length > 0 && (
          <div>
            <p className="text-sm font-semibold text-danger">Hạn chế</p>
            <ul className="mt-1 space-y-0.5 text-sm text-text-secondary">
              {summary.cons.map((c) => (
                <li key={c}>• {c}</li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </Card>
  );
}

/**
 * AI-generated summary of a listing's reviews (ai SummarizeReviews via the
 * gateway). An async server component rendered inside a Suspense boundary, so a
 * slow ai never delays the page's first byte. Renders nothing when the
 * listing has no reviews or the service is unavailable or fails.
 */
export async function AiReviewSummary({
  listingId,
  reviewsPromise,
}: {
  listingId: string;
  /** Shared with the review list so the reviews are fetched once. */
  reviewsPromise: Promise<ViewReview[]>;
}) {
  const summary = await reviewsPromise
    .then((reviews) =>
      summarizeReviews(
        listingId,
        reviews.map((r) => ({ rating: r.rating, comment: r.comment })),
      ),
    )
    .catch(() => null);
  if (!summary) return null;
  return <AiReviewSummaryCard summary={summary} listingId={listingId} />;
}
