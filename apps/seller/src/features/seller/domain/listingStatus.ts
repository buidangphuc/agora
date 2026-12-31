import {
  ListingStatus,
  ModerationReason,
} from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import type { TagColor } from "@fe-platform/ui/adapters/Tag";

type SellerListingStatus = Exclude<
  ListingStatus,
  ListingStatus.UNSPECIFIED | ListingStatus.DELETED
>;

interface ListingStatusView {
  value: string;
  text: string;
  color: TagColor;
}

const VIEWS: Record<SellerListingStatus, Omit<ListingStatusView, "text">> = {
  [ListingStatus.PUBLISHED]: {
    value: "published",
    color: "success",
  },
  [ListingStatus.DRAFT]: { value: "draft", color: "neutral" },
  [ListingStatus.PENDING_REVIEW]: {
    value: "pending_review",
    color: "warning",
  },
  [ListingStatus.REJECTED]: {
    value: "rejected",
    color: "danger",
  },
  [ListingStatus.HELD]: { value: "held", color: "warning" },
  [ListingStatus.BANNED]: { value: "banned", color: "danger" },
};

const entries = Object.entries(VIEWS).map(([status, view]) => ({
  ...view,
  text: labelOf("listingStatus", ListingStatus[Number(status)]),
  status: Number(status) as ListingStatus,
}));

export const LISTING_STATUSES = entries.map((entry) => entry.value);

export const LISTING_STATUS_OPTIONS = [
  { value: "all", label: "Tất cả" },
  ...entries.map((entry) => ({ value: entry.value, label: entry.text })),
];

export function listingStatusView(
  value: string,
): (ListingStatusView & { status: ListingStatus }) | undefined {
  return entries.find((entry) => entry.value === value);
}

export function isHeldByShop(listing: {
  status: string;
  moderation?: { reason: ModerationReason };
}): boolean {
  return (
    listing.status === "held" &&
    listing.moderation?.reason === ModerationReason.SHOP_NOT_ACTIVE
  );
}

export function isListingLocked(listing: {
  status: string;
  moderation?: { reason: ModerationReason };
}): boolean {
  return (
    listing.status === "banned" ||
    (listing.status === "held" && !isHeldByShop(listing))
  );
}
