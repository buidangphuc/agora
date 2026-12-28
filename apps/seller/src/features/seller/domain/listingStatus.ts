import {
  ListingStatus,
  ModerationReason,
} from "@fe-platform/contract/platform/listing/v1/listing_pb";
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

const VIEWS: Record<SellerListingStatus, ListingStatusView> = {
  [ListingStatus.PUBLISHED]: {
    value: "published",
    text: "Đang bán",
    color: "success",
  },
  [ListingStatus.DRAFT]: { value: "draft", text: "Bản nháp", color: "neutral" },
  [ListingStatus.PENDING_REVIEW]: {
    value: "pending_review",
    text: "Chờ duyệt",
    color: "warning",
  },
  [ListingStatus.REJECTED]: {
    value: "rejected",
    text: "Bị từ chối",
    color: "danger",
  },
  [ListingStatus.HELD]: { value: "held", text: "Tạm ẩn", color: "warning" },
  [ListingStatus.BANNED]: { value: "banned", text: "Bị khóa", color: "danger" },
};

const entries = Object.entries(VIEWS).map(([status, view]) => ({
  ...view,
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
