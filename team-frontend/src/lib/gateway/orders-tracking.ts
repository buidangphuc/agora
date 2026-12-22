import "server-only";

import { formatDateTime } from "@/domain/dateTime";
import {
  type SagaStep,
  type Shipment,
  type ShipmentCheckpoint,
  ShipmentStatus,
} from "@/generated/platform/order/v1/order_pb.js";
import { gateway } from "./orders-shared.js";

// ---------------------------------------------------------------------------
// Post-purchase: shipment tracking timeline + saga steps
// ---------------------------------------------------------------------------

export interface ViewShipmentCheckpoint {
  timestamp: string;
  location: string;
  description: string;
}

export interface ViewShipment {
  id: string;
  carrier: string;
  trackingCode: string;
  status: ShipmentStatus;
  statusText: string;
  checkpoints: ViewShipmentCheckpoint[];
}

export interface ViewSagaStep {
  name: string;
  status: string;
  detail: string;
  timestamp: string;
}

function fmtTs(ts?: { seconds: bigint }): string {
  if (!ts) return "";
  return formatDateTime(Number(ts.seconds) * 1000);
}

function getShipmentStatusText(s: ShipmentStatus): string {
  switch (s) {
    case ShipmentStatus.PENDING:
      return "Chờ lấy hàng";
    case ShipmentStatus.PICKED_UP:
      return "Đã lấy hàng";
    case ShipmentStatus.IN_TRANSIT:
      return "Đang vận chuyển";
    case ShipmentStatus.DELIVERED:
      return "Đã giao hàng";
    case ShipmentStatus.FAILED:
      return "Giao hàng thất bại";
    default:
      return "Chưa xác định";
  }
}

function mapCheckpoint(c: ShipmentCheckpoint): ViewShipmentCheckpoint {
  return {
    timestamp: fmtTs(c.timestamp),
    location: c.location,
    description: c.description,
  };
}

function mapShipment(s: Shipment): ViewShipment {
  return {
    id: s.id,
    carrier: s.carrier,
    trackingCode: s.trackingCode,
    status: s.status,
    statusText: getShipmentStatusText(s.status),
    checkpoints: s.checkpoints.map(mapCheckpoint),
  };
}

function mapSagaStep(s: SagaStep): ViewSagaStep {
  return {
    name: s.name,
    status: s.status,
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
