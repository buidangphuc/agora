import {
  ParcelReason,
  ParcelState,
} from "@fe-platform/contract/platform/logistics/v1/logistics_pb";

export const MAX_MOVES = 50;
export const MAX_NOTE = 200;

export const STATES: readonly number[] = Object.values(ParcelState).filter(
  (value): value is number => typeof value === "number" && value !== 0,
);

export const REASONS: readonly number[] = Object.values(ParcelReason).filter(
  (value): value is number => typeof value === "number" && value !== 0,
);

const FINAL_STATES: readonly number[] = [
  ParcelState.DELIVERED,
  ParcelState.RETURNED,
  ParcelState.CANCELLED,
  ParcelState.LOST,
  ParcelState.DAMAGED,
];

const REASON_STATES: readonly number[] = [
  ParcelState.DELIVERY_FAILED,
  ParcelState.CANCELLED,
];

export const RETRY_AND_RETURN: readonly number[] = [
  ParcelState.OUT_FOR_DELIVERY,
  ParcelState.RETURNING,
];

export const isFinalState = (state: number) => FINAL_STATES.includes(state);
export const needsReason = (state: number) => REASON_STATES.includes(state);

export interface ParcelRef {
  code: string;
  version: number;
}

export interface MoveInput {
  code: string;
  toState: number;
  expectedVersion: number;
  reason: number;
  note: string;
  requestKey: string;
}

export interface MoveResultRow {
  code: string;
  refusal: number | null;
}

export type MoveProblem =
  | "forbidden"
  | "invalid"
  | "unavailable"
  | "uncertain"
  | "partial";

export type MoveOutcome =
  | { ok: true; results: MoveResultRow[] }
  | { ok: false; problem: MoveProblem; words?: string };

export function newRequestKey(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
    byte.toString(16).padStart(2, "0"),
  ).join("");
}

export function commonMoves(
  parcels: readonly { allowedMoves: number[] }[],
): number[] {
  const [first, ...rest] = parcels;
  if (!first) return [];
  return first.allowedMoves.filter((move) =>
    rest.every((parcel) => parcel.allowedMoves.includes(move)),
  );
}

export function commonState(
  parcels: readonly { state: number }[],
): number | undefined {
  const state = parcels[0]?.state;
  return parcels.every((parcel) => parcel.state === state) ? state : undefined;
}
