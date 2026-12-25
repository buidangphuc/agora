import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Tag, type TagColor } from "@fe-platform/ui/adapters/Tag";

import { listingStatusView } from "./domain/listingStatus";

export function ListingStatusTag({ status }: { status: string }) {
  const entry = listingStatusView(status) ?? {
    color: "neutral" as const,
    text: "Chưa xác định",
  };
  return <Tag color={entry.color}>{entry.text}</Tag>;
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
