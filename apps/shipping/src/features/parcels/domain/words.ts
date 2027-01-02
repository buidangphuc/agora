import { ParcelState } from "@fe-platform/contract/platform/logistics/v1/logistics_pb";
import {
  SHIPPING_BRAND,
  moveRefusalText,
  parcelDirectionText,
  parcelMoveText,
  parcelReasonText,
  parcelStateText,
} from "@fe-platform/contract/views/parcels";
import type { StatusMeaning } from "@fe-platform/ui/adapters/StatusTag";

export const BRAND = SHIPPING_BRAND.vi;

export const stateText = (state: number) => parcelStateText(state, "vi");
export const overviewText = (state: number) =>
  state === ParcelState.DELIVERY_FAILED ? "Giao thất bại" : stateText(state);
export const reasonText = (reason: number) => parcelReasonText(reason, "vi");
export const refusalText = (refusal: number) => moveRefusalText(refusal, "vi");
export const directionText = (direction: number) =>
  parcelDirectionText(direction, "vi");
export const moveText = (to: number, from?: number) =>
  parcelMoveText(to, "vi", from);

const MEANING: Record<ParcelState, StatusMeaning> = {
  [ParcelState.UNSPECIFIED]: "stopped",
  [ParcelState.AWAITING_PICKUP]: "waiting",
  [ParcelState.PICKED_UP]: "running",
  [ParcelState.IN_TRANSIT]: "running",
  [ParcelState.OUT_FOR_DELIVERY]: "running",
  [ParcelState.DELIVERED]: "done",
  [ParcelState.DELIVERY_FAILED]: "refused",
  [ParcelState.RETURNING]: "running",
  [ParcelState.RETURNED]: "done",
  [ParcelState.CANCELLED]: "stopped",
  [ParcelState.LOST]: "refused",
  [ParcelState.DAMAGED]: "refused",
};

export const stateMeaning = (state: number): StatusMeaning =>
  MEANING[state as ParcelState] ?? "stopped";
