import { redirectGuestToLogin } from "@fe-platform/session/guest-guard";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Result } from "@fe-platform/ui/adapters/Result";
import { notFound } from "next/navigation";

import { ReviewReplyForm } from "@/features/reviews/ReviewReplyForm";
import { REVIEWS_PAGE_SIZE } from "@/features/reviews/domain";
import { LinkButton } from "@/features/seller/LinkButton";
import { SellerPagination } from "@/features/seller/SellerPagination";
import {
  type SearchParams,
  parseListParams,
} from "@/features/seller/domain/listParams";
import { PRODUCTS_HREF } from "@/features/seller/nav";
import { getListing } from "@/lib/gateway/listings";
import { listListingReviews } from "@/lib/gateway/reviews";
import { getPrincipal, hasScope } from "@/lib/gateway/session";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";

export const dynamic = "force-dynamic";

export const metadata = { title: "Đánh giá sản phẩm" };

export default async function SellerReviewsPage(props: {
  params: Promise<{ id: string }>;
  searchParams: Promise<SearchParams>;
}) {
  const { id } = await props.params;
  const path = `/seller/${encodeURIComponent(id)}/reviews`;
  const principal = getPrincipal();
  if (!principal) redirectGuestToLogin(path);
  if (!hasScope("listing.write")) return null;

  const listing = await getListing(id);
  if (!listing) notFound();
  if (listing.sellerId !== principal?.id) {
    return (
      <Result
        status="error"
        title="Không có quyền xem"
        subTitle="Bạn không phải là người sở hữu sản phẩm này."
        extra={<LinkButton href="/seller">Quay lại Kênh người bán</LinkButton>}
      />
    );
  }

  const result = await listListingReviews(
    id,
    parseListParams(await props.searchParams).page,
  );

  return (
    <>
      <PageHeader
        app="work"
        title="Đánh giá sản phẩm"
        description={listing.title}
        back={{ href: PRODUCTS_HREF, label: "Tất cả sản phẩm" }}
      />
      {result === null ? (
        <Alert
          type="error"
          title="Không tải được đánh giá. Vui lòng thử lại sau."
        />
      ) : result.total === 0 ? (
        <Empty description="Chưa có đánh giá nào" />
      ) : (
        <>
          <ul className="space-y-4">
            {result.reviews.map((r) => (
              <li key={r.id} data-testid="seller-review">
                <Card padded>
                  <div className="space-y-3">
                    <p className="flex flex-wrap items-center gap-x-2 text-sm text-text-secondary">
                      <span className="font-semibold text-text-primary">
                        {r.author}
                      </span>
                      <span>{`${r.rating} sao`}</span>
                      <span>{r.createdAt}</span>
                    </p>
                    <p className="whitespace-pre-wrap break-words text-text-primary">
                      {r.comment}
                    </p>
                    {r.reply ? (
                      <div className="space-y-1 rounded-xl bg-surface-muted p-4 text-sm">
                        <p className="font-semibold text-text-primary">
                          {`Phản hồi của shop · ${r.reply.createdAt}`}
                        </p>
                        <p className="whitespace-pre-wrap break-words text-text-primary">
                          {r.reply.body}
                        </p>
                      </div>
                    ) : (
                      <ReviewReplyForm listingId={id} reviewId={r.id} />
                    )}
                  </div>
                </Card>
              </li>
            ))}
          </ul>
          <SellerPagination
            current={result.page}
            total={result.total}
            pageSize={REVIEWS_PAGE_SIZE}
            hrefFor={(p) => `${path}?page=${p}`}
          />
        </>
      )}
    </>
  );
}
