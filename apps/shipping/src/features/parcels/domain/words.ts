import {
  SHIPPING_BRAND,
  moveRefusalText,
  parcelDirectionText,
  parcelMoveText,
  parcelReasonText,
  parcelStateText,
} from "@fe-platform/contract/views/parcels";

export const BRAND = SHIPPING_BRAND.vi;

export const stateText = (state: number) => parcelStateText(state, "vi");
export const reasonText = (reason: number) => parcelReasonText(reason, "vi");
export const refusalText = (refusal: number) => moveRefusalText(refusal, "vi");
export const directionText = (direction: number) =>
  parcelDirectionText(direction, "vi");
export const moveText = (to: number, from?: number) =>
  parcelMoveText(to, "vi", from);
