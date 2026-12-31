import "server-only";

import { formatDate } from "@/domain/dateTime";
import { REVIEWS_PAGE_SIZE } from "@/features/reviews/domain";
import type { Review } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export interface ViewListingReview {
  id: string;
  author: string;
  rating: number;
  comment: string;
  createdAt: string;
  reply: { body: string; createdAt: string } | null;
}

export interface ListingReviewsPage {
  reviews: ViewListingReview[];
  total: number;
  page: number;
}

function dateOf(at?: { seconds: bigint }): string {
  return at ? formatDate(Number(at.seconds) * 1000) : "";
}

function mapReview(r: Review): ViewListingReview {
  return {
    id: r.id,
    author: r.authorErased
      ? labelOf("erasedText", "PERSON")
      : r.userName || "Người mua",
    rating: r.rating,
    comment: r.comment,
    createdAt: dateOf(r.createdAt),
    reply: r.reply
      ? { body: r.reply.body, createdAt: dateOf(r.reply.createdAt) }
      : null,
  };
}

/** One page of the visible reviews of a listing, newest first; null when they cannot be read. */
export async function listListingReviews(
  listingId: string,
  page: number,
): Promise<ListingReviewsPage | null> {
  const { engagement } = makeClients(getToken());
  const read = (n: number) =>
    engagement.listReviews({
      listingId,
      page: {
        cursor: String((n - 1) * REVIEWS_PAGE_SIZE),
        pageSize: REVIEWS_PAGE_SIZE,
      },
    });
  try {
    let shown = page;
    let res = await read(shown);
    const total = Number(res.page?.total ?? 0);
    const last = Math.max(1, Math.ceil(total / REVIEWS_PAGE_SIZE));
    if (shown > last) {
      shown = last;
      res = await read(shown);
    }
    return { reviews: res.reviews.map(mapReview), total, page: shown };
  } catch {
    return null;
  }
}

export async function replyToReview(
  reviewId: string,
  body: string,
): Promise<void> {
  await makeClients(getToken()).engagement.replyToReview({ reviewId, body });
}
