import {
  formatDateTime,
  formatNumericDate,
} from "@fe-platform/contract/date-time";
import type {
  Parcel,
  ParcelEvent,
} from "@fe-platform/contract/platform/logistics/v1/logistics_pb";

export interface ProvinceOption {
  code: number;
  name: string;
}

export interface ParcelRow {
  code: string;
  direction: number;
  orderId: string;
  shopId: string;
  shopName: string;
  state: number;
  version: number;
  attempts: number;
  fromProvince: string;
  toProvince: string;
  amountToCollect: number;
  goodsValue: number;
  promisedAt: string;
  allowedMoves: number[];
}

export interface EventRow {
  version: number;
  state: number;
  reason: number;
  note: string;
  actorId: string;
  at: string;
}

const MISSING = "—";

export function toParcelRow(
  parcel: Parcel,
  provinces: readonly ProvinceOption[],
  shops: Record<string, string> = {},
): ParcelRow {
  const province = (code: number) =>
    provinces.find((option) => option.code === code)?.name ?? MISSING;
  return {
    code: parcel.code,
    direction: parcel.direction,
    orderId: parcel.orderId,
    shopId: parcel.shopId,
    shopName: shops[parcel.shopId] ?? parcel.shopId,
    state: parcel.state,
    version: Number(parcel.version),
    attempts: parcel.attempts,
    fromProvince: province(parcel.fromProvince),
    toProvince: province(parcel.toProvince),
    amountToCollect: Number(parcel.amountToCollect),
    goodsValue: Number(parcel.goodsValue),
    promisedAt: parcel.promisedAt
      ? formatNumericDate(parcel.promisedAt.toDate())
      : MISSING,
    allowedMoves: [...parcel.allowedMoves],
  };
}

export function toEventRow(event: ParcelEvent): EventRow {
  return {
    version: Number(event.version),
    state: event.state,
    reason: event.reason,
    note: event.note,
    actorId: event.actorId,
    at: event.occurredAt ? formatDateTime(event.occurredAt.toDate()) : MISSING,
  };
}
