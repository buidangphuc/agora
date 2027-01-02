import { type Answer, answer } from "@/lib/gateway/words";
import "server-only";

import { REVIEWS_PAGE_SIZE } from "@/features/admin/domain/reviewParams";
import {
  type HiddenReview,
  HideReviewReason,
  type Review,
  type UnhideReviewReason,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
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
  hiddenAt?: string;
  hideReason?: string;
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
    author: r.authorErased
      ? labelOf("erasedText", "PERSON")
      : r.userName || "Người mua",
    rating: r.rating,
    comment: r.comment,
    photos: r.mediaUrls.filter(isWebAddress),
    verified: r.verifiedPurchase,
    createdAt: r.createdAt?.toDate().toISOString() ?? "",
  };
}

function mapHiddenReview(h: HiddenReview): ReviewRow[] {
  if (!h.review) return [];
  return [
    {
      ...mapReview(h.review),
      hiddenAt: h.hiddenAt?.toDate().toISOString() ?? "",
      hideReason: [
        h.reasonCode
          ? labelOf("hideReviewReason", HideReviewReason[h.reasonCode])
          : "",
        h.reason,
      ]
        .filter(Boolean)
        .join(": "),
    },
  ];
}

async function readPage(
  page: number,
  read: (page: { cursor: string; pageSize: number }) => Promise<{
    items: ReviewRow[];
    total: number;
  }>,
): Promise<ListReviewsResult> {
  const at = (n: number) =>
    read({
      cursor: String((n - 1) * REVIEWS_PAGE_SIZE),
      pageSize: REVIEWS_PAGE_SIZE,
    });
  try {
    let shown = page;
    let res = await at(shown);
    const last = Math.max(1, Math.ceil(res.total / REVIEWS_PAGE_SIZE));
    if (shown > last) {
      shown = last;
      res = await at(shown);
    }
    return { status: "ok", ...res, page: shown };
  } catch (err) {
    return reportErrorStatus(err);
  }
}

export async function listReviews(
  listingId: string,
  rating: number,
  page: number,
): Promise<ListReviewsResult> {
  return readPage(page, async (p) => {
    const res = await makeClients(getToken()).engagement.listReviews(
      { listingId, ratingFilter: rating, page: p },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      items: res.reviews.map(mapReview),
      total: Number(res.page?.total ?? 0),
    };
  });
}

export async function listHiddenReviews(
  listingId: string,
  page: number,
): Promise<ListReviewsResult> {
  return readPage(page, async (p) => {
    const res = await makeClients(getToken()).engagement.listHiddenReviews(
      { listingId, page: p },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      items: res.reviews.flatMap(mapHiddenReview),
      total: Number(res.page?.total ?? 0),
    };
  });
}

export async function hideReview(
  reviewId: string,
  reasonCode: HideReviewReason,
  reason: string,
): Promise<Answer<"ok" | ReportErrorStatus>> {
  try {
    const { engagement } = makeClients(getToken());
    await engagement.hideReview(
      { reviewId, reasonCode, reason },
      { timeoutMs: TIMEOUT_MS },
    );
    return "ok";
  } catch (err) {
    return answer(reportErrorStatus(err).status, err);
  }
}

export async function unhideReview(
  reviewId: string,
  reasonCode: UnhideReviewReason,
  reason: string,
): Promise<Answer<"ok" | ReportErrorStatus>> {
  try {
    const { engagement } = makeClients(getToken());
    await engagement.unhideReview(
      { reviewId, reasonCode, reason },
      { timeoutMs: TIMEOUT_MS },
    );
    return "ok";
  } catch (err) {
    return answer(reportErrorStatus(err).status, err);
  }
}
