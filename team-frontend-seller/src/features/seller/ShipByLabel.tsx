import { Tag } from "@/components/ui/Tag";
import type { ViewOrder } from "@/lib/gateway/orders";
import { formatShipBy, isOverdue } from "./domain/shipBy";

/** Ship-by deadline text plus an overdue tag; "-" when there is no deadline. */
export function ShipByLabel({ order }: { order: ViewOrder }) {
  return (
    <span className="inline-flex items-center gap-1">
      <span>{order.shipBy ? formatShipBy(order.shipBy) : "-"}</span>
      {isOverdue(order) && <Tag color="danger">Quá hạn</Tag>}
    </span>
  );
}
