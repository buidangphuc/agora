import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { Tag, type TagColor } from "@fe-platform/ui/adapters/Tag";

import type { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";

import { isHeldByShop, listingStatusView } from "./domain/listingStatus";

export function ListingStatusTag({
  status,
  moderation,
}: { status: string; moderation?: { reason: ModerationReason } }) {
  const entry = listingStatusView(status) ?? {
    color: "neutral" as const,
    text: labelOf("listingStatus", status),
  };
  const text = isHeldByShop({ status, moderation })
    ? "Tạm ẩn do cửa hàng"
    : entry.text;
  return <Tag color={entry.color}>{text}</Tag>;
}

const ORDER: Partial<Record<OrderStatus, TagColor>> = {
  [OrderStatus.PENDING]: "warning",
  [OrderStatus.PAID]: "info",
  [OrderStatus.SHIPPED]: "primary",
  [OrderStatus.COMPLETED]: "success",
  [OrderStatus.CANCELLED]: "neutral",
};

export function OrderStatusTag({
  status,
  text,
}: { status: OrderStatus; text: string }) {
  return <Tag color={ORDER[status] ?? "neutral"}>{text}</Tag>;
}
