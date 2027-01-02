import { type Answer, answer } from "@/lib/gateway/words";
import "server-only";

import {
  ReferralHoldSignal,
  ReferralRewardResolution,
  ReferralRewardStatus,
} from "@fe-platform/contract/platform/referral/v1/referral_pb";
import {
  type ReportErrorStatus,
  reportErrorStatus,
} from "@fe-platform/contract/views/reports";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

const TIMEOUT_MS = 5000;
const PAGE_SIZE = 20;

export type HeldRewardStatus = "HELD" | "PENDING" | "RELEASED" | "VOID";
export type RewardDecision = "RELEASE" | "VOID";
export type HoldSignal =
  | "SELF_SHOP"
  | "SAME_SHOP"
  | "SIGNUP_BURST"
  | "SMALL_ORDER"
  | "UNKNOWN";

export interface HeldRewardRow {
  id: string;
  referrerId: string;
  refereeId: string;
  orderId: string;
  sellerId: string;
  orderTotal: number;
  amountXu: number;
  status: HeldRewardStatus;
  signals: HoldSignal[];
  /** ISO-8601 UTC. */
  createdAt: string;
  resolution: RewardDecision | "";
  resolvedBy: string;
  resolvedAt: string;
  note: string;
}

export type ListHeldRewardsResult =
  | { status: "ok"; rows: HeldRewardRow[]; nextCursor: string }
  | { status: ReportErrorStatus };

const SIGNALS: Record<ReferralHoldSignal, HoldSignal> = {
  [ReferralHoldSignal.UNSPECIFIED]: "UNKNOWN",
  [ReferralHoldSignal.SELF_SHOP]: "SELF_SHOP",
  [ReferralHoldSignal.SAME_SHOP]: "SAME_SHOP",
  [ReferralHoldSignal.SIGNUP_BURST]: "SIGNUP_BURST",
  [ReferralHoldSignal.SMALL_ORDER]: "SMALL_ORDER",
};

const DECISIONS: Record<ReferralRewardResolution, RewardDecision | ""> = {
  [ReferralRewardResolution.UNSPECIFIED]: "",
  [ReferralRewardResolution.RELEASE]: "RELEASE",
  [ReferralRewardResolution.VOID]: "VOID",
};

export async function listHeldRewards(
  status: HeldRewardStatus,
  cursor: string,
): Promise<ListHeldRewardsResult> {
  try {
    const res = await makeClients(getToken()).referral.listHeldRewards(
      {
        status: ReferralRewardStatus[status],
        page: { cursor, pageSize: PAGE_SIZE },
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      nextCursor: res.page?.nextCursor ?? "",
      rows: res.rewards.map((r) => ({
        id: r.rewardId,
        referrerId: r.referrerId,
        refereeId: r.refereeId,
        orderId: r.orderId,
        sellerId: r.sellerId,
        orderTotal: Number(r.orderTotal),
        amountXu: Number(r.amountXu),
        status,
        signals: r.signals.map((s) => SIGNALS[s] ?? "UNKNOWN"),
        createdAt: r.createdAt?.toDate().toISOString() ?? "",
        resolution: DECISIONS[r.resolution] ?? "",
        resolvedBy: r.resolvedBy,
        resolvedAt: r.resolvedAt?.toDate().toISOString() ?? "",
        note: r.note,
      })),
    };
  } catch (err) {
    return reportErrorStatus(err);
  }
}

export async function resolveHeldReward(
  rewardId: string,
  decision: RewardDecision,
  note: string,
): Promise<Answer<"ok" | ReportErrorStatus>> {
  try {
    await makeClients(getToken()).referral.resolveHeldReward(
      { rewardId, resolution: ReferralRewardResolution[decision], note },
      { timeoutMs: TIMEOUT_MS },
    );
    return "ok";
  } catch (err) {
    return answer(reportErrorStatus(err).status, err);
  }
}
