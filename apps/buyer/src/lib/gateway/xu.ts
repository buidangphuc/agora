import "server-only";

import { createPromiseClient } from "@connectrpc/connect";

import { formatDateTime, formatNumericDate } from "@/domain/dateTime";
import { XuService } from "@fe-platform/contract/platform/promotion/v1/xu_connect";
import { XuEntryKind } from "@fe-platform/contract/platform/promotion/v1/xu_pb";
import { gatewayTransport } from "@fe-platform/gateway-server";

import { getToken } from "./session.js";

function xu() {
  return createPromiseClient(
    XuService,
    gatewayTransport({ token: getToken() }),
  );
}

export interface ViewXu {
  balance: number;
  streak: number;
  nextExpiryXu: number;
  nextExpiryDate: string;
}

export interface CheckInResult {
  streak: number;
  earned: number;
  balance: number;
}

export type ViewXuEntryKind =
  | "CHECK_IN"
  | "REFERRAL"
  | "EXPIRE"
  | "SPEND"
  | "RETURN"
  | "UNKNOWN";

export interface ViewXuEntry {
  id: string;
  kind: ViewXuEntryKind;
  amount: number;
  createdAt: string;
  /** Set on spent and returned xu. */
  orderId: string;
}

export interface ViewXuEntries {
  entries: ViewXuEntry[];
  nextCursor: string;
}

const KINDS: Partial<Record<XuEntryKind, ViewXuEntryKind>> = {
  [XuEntryKind.CHECK_IN]: "CHECK_IN",
  [XuEntryKind.REFERRAL]: "REFERRAL",
  [XuEntryKind.EXPIRE]: "EXPIRE",
  [XuEntryKind.SPEND]: "SPEND",
  [XuEntryKind.RETURN]: "RETURN",
};

export async function getMyXu(): Promise<ViewXu> {
  const res = await xu().getMyXu({});
  return {
    balance: Number(res.balanceXu),
    streak: res.streak,
    nextExpiryXu: Number(res.nextExpiryXu),
    nextExpiryDate: res.nextExpiryAt
      ? formatNumericDate(Number(res.nextExpiryAt.seconds) * 1000)
      : "",
  };
}

export async function checkIn(): Promise<CheckInResult> {
  const res = await xu().checkIn({});
  return {
    streak: res.streak,
    earned: Number(res.earnedXu),
    balance: Number(res.balanceXu),
  };
}

export async function listMyXuEntries(cursor: string): Promise<ViewXuEntries> {
  const res = await xu().listMyXuEntries({ page: { cursor } });
  return {
    entries: res.entries.map((e) => ({
      id: e.id,
      kind: KINDS[e.kind] ?? "UNKNOWN",
      amount: Number(e.amountXu),
      orderId: e.orderId ?? "",
      createdAt: e.createdAt
        ? formatDateTime(Number(e.createdAt.seconds) * 1000)
        : "",
    })),
    nextCursor: res.page?.nextCursor ?? "",
  };
}
