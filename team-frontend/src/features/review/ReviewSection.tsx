import { Suspense } from "react";

import { Rate } from "@/components/ui/Rate";
import { starCount } from "@/features/listing/domain/pdp";
import type {
  ViewRatingSummary,
  ViewReview,
  ViewReviewsPage,
} from "@/lib/gateway/reviews";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Progress } from "@fe-platform/ui/adapters/Progress";
import { Skeleton } from "@fe-platform/ui/adapters/Skeleton";
import { AiReviewSummary } from "./AiReviewSummary";
import { ReviewList } from "./ReviewList";
import { ReviewOrdersHint } from "./ReviewOrdersHint";
import { ReviewRatingFilter } from "./ReviewRatingFilter";

const STARS = [5, 4, 3, 2, 1];

/** Footprint of the AI summary card while team-ai answers. */
export function AiSummarySkeleton() {
  return (
    <Card padded>
      <Skeleton variant="text" lines={4} />
    </Card>
  );
}

/** Footprint of the review list while it loads. */
export function ReviewListSkeleton() {
  return (
    <div className="space-y-6 py-2">
      <Skeleton variant="text" lines={3} />
      <Skeleton variant="text" lines={3} />
    </div>
  );
}

/**
 * "Đánh giá" section (`#reviews`, always rendered). The summary box, filter and
 * heading come from the rating summary (critical data); the AI summary and the
 * review list stream in their own Suspense boundaries.
 */
export function ReviewSection({
  listingId,
  summary,
  reviewsPromise,
  pagePromise,
  rating,
  variant,
  isAdmin = false,
}: {
  listingId: string;
  summary: ViewRatingSummary;
  /** First-100 sample for the AI summary. */
  reviewsPromise: Promise<ViewReview[]>;
  /** The server page of the list for `?rpage=` / `?rating=`. */
  pagePromise: Promise<ViewReviewsPage>;
  rating: number;
  variant?: string;
  isAdmin?: boolean;
}) {
  const rated = summary.reviewCount > 0;

  return (
    <section
      id="reviews"
      aria-labelledby="reviews-heading"
      className="scroll-mt-40"
    >
      <Card padded>
        <div className="space-y-6">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2
                id="reviews-heading"
                className="text-xl font-semibold tracking-tight text-text-primary"
              >
                ĐÁNH GIÁ SẢN PHẨM
              </h2>
              <p className="mt-1 text-sm text-text-secondary">
                Nhận xét thực tế từ người mua hàng đã trải nghiệm
              </p>
            </div>
          </div>
          {rated && <ReviewOrdersHint />}

          <Suspense fallback={<AiSummarySkeleton />}>
            <AiReviewSummary
              listingId={listingId}
              reviewsPromise={reviewsPromise}
            />
          </Suspense>

          <div
            data-testid="review-summary"
            className="flex flex-col gap-6 rounded-2xl bg-surface-muted p-5 sm:p-6 md:flex-row md:items-center md:gap-8"
          >
            <div className="space-y-2 text-center md:min-w-44 md:border-r md:border-border-subtle md:pr-8">
              {rated ? (
                <>
                  <div className="text-4xl font-semibold tracking-tight text-text-primary">
                    {summary.averageRating.toFixed(1)}{" "}
                    <span className="text-base font-normal text-text-secondary">
                      / 5
                    </span>
                  </div>
                  <Rate
                    readOnly
                    size="md"
                    value={summary.averageRating}
                    className="justify-center"
                  />
                  <p className="text-sm text-text-secondary">
                    từ {summary.reviewCount} đánh giá đã mua hàng
                  </p>
                </>
              ) : (
                <p className="text-sm text-text-secondary">Chưa có đánh giá</p>
              )}
            </div>

            <div className="min-w-0 flex-1 space-y-5">
              {rated && (
                <ul className="space-y-2">
                  {STARS.map((star) => {
                    const count = starCount(summary.breakdown, star);
                    return (
                      <li
                        key={star}
                        className="flex items-center gap-3 text-sm"
                      >
                        <span className="w-12 shrink-0 text-text-secondary">
                          {star} sao
                        </span>
                        <div className="flex-1">
                          <Progress
                            size="sm"
                            showInfo={false}
                            percent={(count / summary.reviewCount) * 100}
                            label={`${star} sao: ${count} đánh giá`}
                          />
                        </div>
                        <span className="w-8 shrink-0 text-right text-text-secondary">
                          {count}
                        </span>
                      </li>
                    );
                  })}
                </ul>
              )}
              <ReviewRatingFilter
                total={summary.reviewCount}
                breakdown={summary.breakdown}
                current={rating}
              />
            </div>
          </div>

          <Suspense fallback={<ReviewListSkeleton />}>
            <ReviewList
              listingId={listingId}
              pagePromise={pagePromise}
              rating={rating}
              variant={variant}
              isAdmin={isAdmin}
            />
          </Suspense>
        </div>
      </Card>
    </section>
  );
}
