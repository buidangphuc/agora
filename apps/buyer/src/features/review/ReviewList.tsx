import { Rate } from "@/components/ui/Rate";
import { REVIEWS_PAGE_SIZE, pdpHref } from "@/features/listing/domain/pdp";
import type { ViewReview, ViewReviewsPage } from "@/lib/gateway/reviews";
import { Avatar } from "@fe-platform/ui/adapters/Avatar";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Image } from "@fe-platform/ui/adapters/Image";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Tag } from "@fe-platform/ui/adapters/Tag";
import { ReviewHelpfulButton } from "./ReviewHelpfulButton";
import { ReviewOrdersHint } from "./ReviewOrdersHint";

function ReviewItem({ review }: { review: ViewReview }) {
  return (
    <li data-testid="review-item" className="space-y-3 py-6 first:pt-0">
      <div className="flex items-start gap-3">
        <Avatar name={review.userName} size="sm" />
        <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <span className="text-sm font-semibold text-text-primary">
            {review.userName}
          </span>
          {review.verifiedPurchase ? (
            <Tag color="success" data-testid="verified-purchase">
              ✓ Đã mua hàng
            </Tag>
          ) : (
            <Tag data-testid="unverified-purchase">Chưa xác minh mua hàng</Tag>
          )}
          <span className="text-xs text-text-secondary">
            {review.createdAt}
          </span>
        </div>
      </div>

      <Rate readOnly size="sm" value={review.rating} />

      <p className="break-words text-base leading-relaxed text-text-primary">
        {review.comment}
      </p>

      {review.mediaUrls.length > 0 && (
        <div className="flex flex-wrap gap-3 pt-1">
          {review.mediaUrls.map((url) => (
            <div
              key={url}
              className="h-20 w-20 shrink-0 overflow-hidden rounded-xl"
            >
              <Image src={url} alt="Ảnh đánh giá" aspect="square" />
            </div>
          ))}
        </div>
      )}

      {review.reply && (
        <div
          data-testid="review-reply"
          className="space-y-1 rounded-xl bg-surface-muted p-4"
        >
          <p className="flex flex-wrap items-center gap-x-2 text-sm font-semibold text-text-primary">
            Phản hồi của shop
            <span className="text-xs font-normal text-text-secondary">
              {review.reply.createdAt}
            </span>
          </p>
          <p className="whitespace-pre-wrap break-words text-sm leading-relaxed text-text-primary">
            {review.reply.body}
          </p>
        </div>
      )}

      <div className="flex flex-wrap items-center gap-3 pt-1">
        <ReviewHelpfulButton
          reviewId={review.id}
          listingId={review.listingId}
          initialCount={review.helpfulCount}
        />
      </div>
    </li>
  );
}

/**
 * The reviews of the "Đánh giá" section: filtered by `?rating=`, 10 per page
 * (`?rpage=`) as served by engagement (the page is requested, not sliced), with Empty states that give the buyer a way out. An async server
 * component, rendered inside its own Suspense boundary.
 */
export async function ReviewList({
  listingId,
  pagePromise,
  rating,
  variant,
}: {
  listingId: string;
  pagePromise: Promise<ViewReviewsPage>;
  rating: number;
  variant?: string;
}) {
  const result = await pagePromise;

  if (result.total === 0 && rating === 0) {
    return (
      <Empty description="Chưa có đánh giá nào" action={<ReviewOrdersHint />} />
    );
  }

  if (result.total === 0) {
    return (
      <Empty
        description={`Không có đánh giá ${rating} sao`}
        action={
          <Link
            href={pdpHref(listingId, { variant }, "reviews")}
            replace
            scroll={false}
            variant="outline"
            size="sm"
          >
            Xem tất cả
          </Link>
        }
      />
    );
  }

  return (
    <div className="space-y-6">
      <ul className="divide-y divide-border-subtle">
        {result.reviews.map((r) => (
          <ReviewItem key={r.id} review={r} />
        ))}
      </ul>
      <Pagination
        current={result.page}
        total={result.total}
        pageSize={REVIEWS_PAGE_SIZE}
        hrefFor={(p) =>
          pdpHref(listingId, { variant, rating, rpage: p }, "reviews")
        }
      />
    </div>
  );
}
