import React from "react";

import { getSagaState, getShipmentTracking } from "@/lib/gateway/orders";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Skeleton } from "@fe-platform/ui/adapters/Skeleton";
import { OrderTimeline } from "./OrderTimeline";

/** Fetches shipment and saga in parallel, then renders the timeline. */
export async function OrderTimelineSection({ orderId }: { orderId: string }) {
  const [shipment, sagaSteps] = await Promise.all([
    getShipmentTracking(orderId),
    getSagaState(orderId),
  ]);
  return (
    <OrderTimeline
      orderId={orderId}
      shipment={shipment}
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
