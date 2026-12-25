import "server-only";

import { XuEntryKind } from "@fe-platform/contract/platform/promotion/v1/xu_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export type XuSource = "CHECK_IN" | "REFERRAL" | "OTHER";

export interface XuLiabilityView {
  open: number;
  expiring: number;
  earned: { source: XuSource; amount: number }[];
}

function sourceOf(kind: XuEntryKind): XuSource {
  if (kind === XuEntryKind.CHECK_IN) return "CHECK_IN";
  if (kind === XuEntryKind.REFERRAL) return "REFERRAL";
  return "OTHER";
}

export async function getXuLiability(): Promise<XuLiabilityView | null> {
  try {
    const res = await makeClients(getToken()).xu.getXuLiability({});
    return {
      open: Number(res.openXu),
      expiring: Number(res.expiringXu),
      earned: res.earned.map((e) => ({
        source: sourceOf(e.kind),
        amount: Number(e.amountXu),
      })),
    };
  } catch {
    return null;
  }
}
