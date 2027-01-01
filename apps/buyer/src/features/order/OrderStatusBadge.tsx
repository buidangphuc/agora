import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Tag, type TagColor } from "@fe-platform/ui/adapters/Tag";
import React from "react";

const orderTone: Partial<Record<OrderStatus, TagColor>> = {
  [OrderStatus.PENDING]: "warning",
  [OrderStatus.PAID]: "info",
  [OrderStatus.SHIPPED]: "info",
  [OrderStatus.COMPLETED]: "success",
  [OrderStatus.CANCELLED]: "neutral",
};

export interface OrderStatusBadgeProps {
  status: OrderStatus;
  /** The status text from the view model (`statusText`). */
  label: string;
  "data-testid"?: string;
}

/** Tone of a status; anything unrecognised is neutral. */
export function orderStatusTone({
  status,
}: Pick<OrderStatusBadgeProps, "status">): TagColor {
  return orderTone[status] ?? "neutral";
}

/**
 * The one place an order status is presented: a `Tag` in a semantic tone
 * (never the brand colour). Server-compatible.
 */
export function OrderStatusBadge({
  status,
  label,
  "data-testid": testId,
}: OrderStatusBadgeProps) {
  return (
    <Tag color={orderStatusTone({ status })} data-testid={testId}>
      {label}
    </Tag>
  );
}
