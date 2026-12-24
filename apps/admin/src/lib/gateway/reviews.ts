import "server-only";

import { REVIEWS_PAGE_SIZE } from "@/features/admin/domain/reviewParams";
import type { Review } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import {
  type ReportErrorStatus,
  reportErrorStatus,
} from "@fe-platform/contract/views/reports";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;

export interface ReviewRow {
  id: string;
  author: string;
  rating: number;
  comment: string;
  photos: string[];
  verified: boolean;
  createdAt: string;
}

export type ListReviewsResult =
  | { status: "ok"; items: ReviewRow[]; total: number; page: number }
  | { status: ReportErrorStatus };

function isWebAddress(url: string): boolean {
  return URL.canParse(url) && /^https?:$/.test(new URL(url).protocol);
}

function mapReview(r: Review): ReviewRow {
  return {
    id: r.id,
    author: r.userName || "Người mua",
    rating: r.rating,
    comment: r.comment,
    photos: r.mediaUrls.filter(isWebAddress),
    verified: r.verifiedPurchase,
    createdAt: r.createdAt?.toDate().toISOString() ?? "",
  };
}

export async function listReviews(
  listingId: string,
  rating: number,
  page: number,
): Promise<ListReviewsResult> {
  try {
    const { engagement } = makeClients(getToken());
    const read = (n: number) =>
      engagement.listReviews(
        {
          listingId,
          ratingFilter: rating,
          page: {
            cursor: String((n - 1) * REVIEWS_PAGE_SIZE),
            pageSize: REVIEWS_PAGE_SIZE,
          },
        },
        { timeoutMs: TIMEOUT_MS },
      );
    let shown = page;
    let res = await read(shown);
    const last = Math.max(
      1,
      Math.ceil(Number(res.page?.total ?? 0) / REVIEWS_PAGE_SIZE),
    );
    if (shown > last) {
      shown = last;
      res = await read(shown);
    }
    return {
      status: "ok",
      items: res.reviews.map(mapReview),
      total: Number(res.page?.total ?? 0),
      page: shown,
    };
  } catch (err) {
    return reportErrorStatus(err);
  }
}

export async function hideReview(
  reviewId: string,
  reason: string,
): Promise<"ok" | ReportErrorStatus> {
  try {
    const { engagement } = makeClients(getToken());
    await engagement.hideReview(
      { reviewId, reason },
      { timeoutMs: TIMEOUT_MS },
    );
    return "ok";
  } catch (err) {
    return reportErrorStatus(err).status;
  }
}
