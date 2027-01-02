import { formatDate } from "../date-time";
import {
  type Bundle,
  type Listing,
  ListingStatus,
  type ModerationReason,
  type VariantOption,
  VariantOptionGroup,
} from "../generated/platform/listing/v1/listing_pb";

export interface ViewCategory {
  id: string;
  name: string;
  slug: string;
  parentId: string;
  displayOrder: number;
  iconUrl: string;
}

export type VariantOptionGroupId = "color" | "size";

/** A listed value (`value` is its slug) or, with an empty `value`, a custom text. */
export interface ViewVariantOption {
  group: VariantOptionGroupId;
  value: string;
  customText: string;
}

export interface ViewVariant {
  id: string;
  listingId: string;
  name: string;
  sku: string;
  price: number;
  stock: number;
  imageUrl: string;
  options: ViewVariantOption[];
}

/** Seller-safe moderation outcome; screen flags are deliberately absent. */
export interface ViewModeration {
  reason: ModerationReason;
  note: string;
  decidedAt: string;
}

export interface ViewListing {
  id: string;
  title: string;
  description: string;
  price: number;
  currency: string;
  status: ListingStatusName;
  sellerId: string;
  imageKeys: string[];
  imageUrl?: string;
  categoryId: string;
  brandCode?: string;
  brandOther?: string;
  originCountry?: string;
  weightGrams?: number;
  stock: number;
  variants: ViewVariant[];
  shipFromProvince: number;
  brandCode?: string;
  brandOther?: string;
  originCountry?: string;
  weightGrams?: number;
  moderation?: ViewModeration;
}

export interface ListingPage {
  items: ViewListing[];
  nextCursor: string;
  total: number;
}

export type ListingStatusName =
  | "draft"
  | "published"
  | "rejected"
  | "pending_review"
  | "banned"
  | "held"
  | "deleted"
  | "unspecified";

function statusLabel(s: ListingStatus): ListingStatusName {
  switch (s) {
    case ListingStatus.DRAFT:
      return "draft";
    case ListingStatus.PUBLISHED:
      return "published";
    case ListingStatus.REJECTED:
      return "rejected";
    case ListingStatus.PENDING_REVIEW:
      return "pending_review";
    case ListingStatus.BANNED:
      return "banned";
    case ListingStatus.HELD:
      return "held";
    case ListingStatus.DELETED:
      return "deleted";
    default:
      return "unspecified";
  }
}

function groupId(g: VariantOptionGroup): VariantOptionGroupId | undefined {
  switch (g) {
    case VariantOptionGroup.COLOR:
      return "color";
    case VariantOptionGroup.SIZE:
      return "size";
    default:
      return undefined;
  }
}

function mapOption(o: VariantOption): ViewVariantOption[] {
  const group = groupId(o.group);
  if (!group) return [];
  const { choice } = o;
  return [
    {
      group,
      value: choice.case === "value" ? choice.value : "",
      customText: choice.case === "customText" ? choice.value : "",
    },
  ];
}

export function mapListing(
  l: Listing,
  imageUrlOf: (key: string) => string,
): ViewListing {
  const imageKeys = l.imageKeys ?? [];
  const variants: ViewVariant[] = (l.variants ?? []).map((v) => ({
    id: v.id,
    listingId: v.listingId,
    name: v.name,
    sku: v.sku,
    price: Number(v.price),
    stock: v.stock,
    imageUrl: v.imageUrl,
    options: (v.options ?? []).flatMap(mapOption),
  }));
  return {
    id: l.id,
    title: l.title,
    description: l.description,
    price: Number(l.price),
    currency: l.currency,
    status: statusLabel(l.status),
    sellerId: l.sellerId,
    imageKeys,
    imageUrl: imageKeys.length > 0 ? imageUrlOf(imageKeys[0]) : undefined,
    categoryId: l.categoryId,
    brandCode: l.brandCode,
    brandOther: l.brandOther,
    originCountry: l.originCountry,
    weightGrams: l.weightGrams,
    stock: l.stock,
    variants,
    shipFromProvince: l.shipFromProvince,
    ...(l.brandCode ? { brandCode: l.brandCode } : {}),
    ...(l.brandOther ? { brandOther: l.brandOther } : {}),
    ...(l.originCountry ? { originCountry: l.originCountry } : {}),
    ...(l.weightGrams ? { weightGrams: l.weightGrams } : {}),
    moderation: l.moderation
      ? {
          reason: l.moderation.reason,
          note: l.moderation.note,
          decidedAt: l.moderation.decidedAt
            ? new Date(
                Number(l.moderation.decidedAt.seconds) * 1000,
              ).toISOString()
            : "",
        }
      : undefined,
  };
}

export interface ViewBundle {
  id: string;
  sellerId: string;
  title: string;
  listingIds: string[];
  bundlePrice: number;
  createdAt: string;
}

export function mapBundle(b: Bundle): ViewBundle {
  let createdAt = "";
  if (b.createdAt) {
    createdAt = formatDate(Number(b.createdAt.seconds) * 1000);
  }
  return {
    id: b.id,
    sellerId: b.sellerId,
    title: b.title,
    listingIds: b.listingIds ?? [],
    bundlePrice: Number(b.bundlePrice),
    createdAt,
  };
}
