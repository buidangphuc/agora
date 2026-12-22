import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Tag, type TagColor } from "@fe-platform/ui/adapters/Tag";

const LISTING: Record<string, { color: TagColor; text: string }> = {
  published: { color: "success", text: "Đang bán" },
  draft: { color: "neutral", text: "Bản nháp" },
  rejected: { color: "danger", text: "Bị từ chối" },
  pending_review: { color: "warning", text: "Chờ duyệt" },
  banned: { color: "danger", text: "Bị khóa" },
  held: { color: "warning", text: "Tạm ẩn" },
};

export function ListingStatusTag({ status }: { status: string }) {
  const entry = LISTING[status] ?? { color: "neutral", text: "Chưa xác định" };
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
