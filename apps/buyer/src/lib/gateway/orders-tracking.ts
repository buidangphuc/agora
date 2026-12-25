import "server-only";

import {
  type ViewShipment,
  fmtTs,
  mapShipment,
} from "@fe-platform/contract/views/orders";
export type {
  ViewShipment,
  ViewShipmentCheckpoint,
} from "@fe-platform/contract/views/orders";

import type {
  SagaStep,
  SagaStepKind,
  SagaStepStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { gateway } from "./orders-shared.js";

// ---------------------------------------------------------------------------
// Post-purchase: shipment tracking timeline + saga steps
// ---------------------------------------------------------------------------

export interface ViewSagaStep {
  kind: SagaStepKind;
  status: SagaStepStatus;
  detail: string;
  timestamp: string;
}

function mapSagaStep(s: SagaStep): ViewSagaStep {
  return {
    kind: s.kind,
    status: s.stepStatus,
    detail: s.detail,
    timestamp: fmtTs(s.timestamp),
  };
}

/** Fetch the shipment (carrier + checkpoints) for an order's tracking timeline.
 * Returns null when no shipment exists yet or the call fails. */
export async function getShipmentTracking(
  orderId: string,
): Promise<ViewShipment | null> {
  try {
    const res = await gateway().order.getShipmentTracking({ orderId });
    return res.shipment ? mapShipment(res.shipment) : null;
  } catch {
    return null;
  }
}

/** Fetch the order saga steps (order → stock → payment → confirm) for the
 * fulfillment timeline. Returns [] on failure. */
export async function getSagaState(orderId: string): Promise<ViewSagaStep[]> {
  try {
    const res = await gateway().order.getSagaState({ orderId });
    return res.steps.map(mapSagaStep);
  } catch {
    return [];
  }
}
