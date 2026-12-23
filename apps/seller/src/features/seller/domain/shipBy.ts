import { formatDateTime } from "@/domain/dateTime";
import type { ViewOrder } from "@/lib/gateway/orders";
import { isToShip } from "./orderStatus";

/** A to-ship order whose ship-by deadline is strictly in the past. */
export function isOverdue(
  o: Pick<ViewOrder, "status" | "paymentMethod" | "shipBy">,
  now: number = Date.now(),
): boolean {
  if (!o.shipBy || !isToShip(o)) return false;
  const t = Date.parse(o.shipBy);
  return !Number.isNaN(t) && t < now;
}

export function formatShipBy(iso: string): string {
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return "-";
  return formatDateTime(t);
}
