export const REVIEWS_PAGE_SIZE = 20;
export const MODERATION_REASON_MAX = 500;
export const STARS = [5, 4, 3, 2, 1] as const;

const MAX_LISTING = 128;

type Raw = Record<string, string | string[] | undefined>;

export interface ReviewParams {
  listing: string;
  rating: number;
  page: number;
  hidden: boolean;
}

function first(v: string | string[] | undefined): string {
  const s = Array.isArray(v) ? v[0] : v;
  return typeof s === "string" ? s.trim() : "";
}

export function parseReviewParams(sp: Raw): ReviewParams {
  const listing = first(sp.listing);
  const rating = first(sp.rating);
  const page = first(sp.page);
  const hidden = first(sp.view) === "hidden";
  return {
    listing: listing.length <= MAX_LISTING ? listing : "",
    rating: !hidden && /^[1-5]$/.test(rating) ? Number(rating) : 0,
    page: /^[1-9]\d{0,5}$/.test(page) ? Number(page) : 1,
    hidden,
  };
}

export function reviewsHref(
  listing: string,
  rating = 0,
  page = 1,
  hidden = false,
): string {
  const q = new URLSearchParams({ listing });
  if (hidden) q.set("view", "hidden");
  if (rating) q.set("rating", String(rating));
  if (page > 1) q.set("page", String(page));
  return `/admin/reviews?${q.toString()}`;
}

function reasonError(name: string, reason: string): string | null {
  const length = [...reason.trim()].length;
  if (length === 0) return `Vui lòng nhập ${name}.`;
  return length > MODERATION_REASON_MAX
    ? `${name[0].toUpperCase()}${name.slice(1)} tối đa ${MODERATION_REASON_MAX} ký tự.`
    : null;
}

export const hideReasonError = (reason: string) =>
  reasonError("lý do ẩn", reason);
export const unhideReasonError = (reason: string) =>
  reasonError("lý do hiện lại", reason);
