import "server-only";

import { Code, ConnectError } from "@connectrpc/connect";
import { ParcelDirection } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import { fmtTs } from "@fe-platform/contract/views/orders";
import {
  type ViewTracking,
  mapTracking,
} from "@fe-platform/contract/views/parcels";
export type {
  ViewTracking,
  ViewTrackingStep,
} from "@fe-platform/contract/views/parcels";

import type {
  SagaStep,
  SagaStepKind,
  SagaStepStatus,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { gateway } from "./orders-shared.js";

// ---------------------------------------------------------------------------
// Post-purchase: parcel tracking timeline + saga steps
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

export type TrackingResult =
  | { status: "ok"; parcel: ViewTracking }
  | { status: "waiting" }
  | { status: "unavailable" };

/** The parcel on its way to the buyer; "waiting" when there is none yet. */
export async function getTracking(orderId: string): Promise<TrackingResult> {
  try {
    const res = await gateway().logistics.getTracking({
      by: { case: "orderId", value: orderId },
    });
    const parcel = mapTracking(res).find(
      (p) => p.direction === ParcelDirection.TO_BUYER,
    );
    return parcel ? { status: "ok", parcel } : { status: "waiting" };
  } catch (err) {
    return err instanceof ConnectError && err.code === Code.NotFound
      ? { status: "waiting" }
      : { status: "unavailable" };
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
