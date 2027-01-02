import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";

import type { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";

import { isHeldByShop, listingStatusView } from "./domain/listingStatus";

export function ListingStatusTag({
  status,
  moderation,
}: { status: string; moderation?: { reason: ModerationReason } }) {
  const entry = listingStatusView(status) ?? {
    meaning: "stopped" as const,
    text: labelOf("listingStatus", status),
  };
  const text = isHeldByShop({ status, moderation })
    ? "Tạm ẩn do cửa hàng"
    : entry.text;
  return <StatusTag meaning={entry.meaning}>{text}</StatusTag>;
}

const ORDER: Partial<Record<OrderStatus, StatusMeaning>> = {
  [OrderStatus.PENDING]: "waiting",
  [OrderStatus.PAID]: "running",
  [OrderStatus.SHIPPED]: "running",
  [OrderStatus.COMPLETED]: "done",
  [OrderStatus.CANCELLED]: "stopped",
};

export function OrderStatusTag({
  status,
  text,
}: { status: OrderStatus; text: string }) {
  return <StatusTag meaning={ORDER[status] ?? "stopped"}>{text}</StatusTag>;
}
