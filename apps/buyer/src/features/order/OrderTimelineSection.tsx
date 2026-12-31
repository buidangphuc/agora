import React from "react";

import {
  type ViewOrder,
  getSagaState,
  getTracking,
} from "@/lib/gateway/orders";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Skeleton } from "@fe-platform/ui/adapters/Skeleton";
import { OrderTimeline } from "./OrderTimeline";

/** Fetches parcel and saga in parallel, then renders the timeline. */
export async function OrderTimelineSection({
  order,
}: {
  order: Pick<ViewOrder, "id" | "status" | "trackingNumber" | "deliveredAt">;
}) {
  const [tracking, sagaSteps] = await Promise.all([
    order.trackingNumber !== "" ? getTracking(order.id) : null,
    getSagaState(order.id),
  ]);
  return (
    <OrderTimeline
      orderId={order.id}
      tracking={tracking}
      awaitsParcel={order.status === OrderStatus.SHIPPED && !order.deliveredAt}
      sagaSteps={sagaSteps}
    />
  );
}

/** Suspense fallback with the footprint of the timeline card. */
export function OrderTimelineSkeleton() {
  return (
    <Card padded>
      <div className="min-h-48">
        <Skeleton variant="text" lines={5} />
      </div>
    </Card>
  );
}
