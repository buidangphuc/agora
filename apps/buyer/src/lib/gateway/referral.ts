/**
 * Server-only gateway module for referral (ReferralService), reached — like
 * every other domain — ONLY through the gateway (ARCHITECTURE Rule 1). A
 * per-request client is built from the caller's httpOnly `session` cookie,
 * mirroring sessions.ts / promotion.ts (ReferralService is not part of the shared
 * makeClients bundle, so it stays a self-contained gateway module). No business
 * logic here: referral owns codes/redemptions/rewards; this module forwards
 * and maps proto → plain view types.
 */
import "server-only";

import { Timestamp } from "@bufbuild/protobuf";
import { createPromiseClient } from "@connectrpc/connect";

import { formatDateTime, formatNumericDate } from "@/domain/dateTime";
import { ReferralService } from "@fe-platform/contract/platform/referral/v1/referral_connect";
import {
  type ReferralReward,
  ReferralRewardReason,
  ReferralRewardStatus,
} from "@fe-platform/contract/platform/referral/v1/referral_pb";

import { gatewayTransport } from "@fe-platform/gateway-server";
import { getToken } from "./session.js";

function referral() {
  const transport = gatewayTransport({ token: getToken() });
  return createPromiseClient(ReferralService, transport);
}

export interface ViewReferral {
  code: string;
  invitedCount: number;
  rewardsTotal: number; // minor units
  pendingXu: number;
  releasedXu: number;
}

export type ViewReferralRewardStatus = "PENDING" | "RELEASED" | "VOID";

export interface ViewReferralReward {
  id: string;
  amount: number; // minor units
  reason: string;
  createdAt: string;
  status: ViewReferralRewardStatus;
  releaseAt: string;
}

function tsToString(ts?: Timestamp): string {
  if (!ts) return "";
  return formatDateTime(Number(ts.seconds) * 1000);
}

function dateToString(ts?: Timestamp): string {
  if (!ts) return "";
  return formatNumericDate(Number(ts.seconds) * 1000);
}

function mapStatus(s: ReferralRewardStatus): ViewReferralRewardStatus {
  if (s === ReferralRewardStatus.RELEASED) return "RELEASED";
  if (s === ReferralRewardStatus.VOID) return "VOID";
  return "PENDING";
}

function reasonLabel(reason: ReferralRewardReason): string {
  return reason === ReferralRewardReason.INVITEE_FIRST_ORDER
    ? "Bạn bè hoàn tất đơn hàng đầu tiên"
    : "Phần thưởng giới thiệu";
}

function mapReward(r: ReferralReward): ViewReferralReward {
  return {
    id: r.id,
    amount: Number(r.amount),
    reason: reasonLabel(r.rewardReason),
    createdAt: tsToString(r.createdAt),
    status: mapStatus(r.status),
    releaseAt: dateToString(r.releaseAt),
  };
}

/** Mint (or return the existing) referral code for the calling user. */
export async function createReferralCode(): Promise<string> {
  const res = await referral().createReferralCode({});
  return res.code;
}

export async function getMyReferral(): Promise<ViewReferral> {
  try {
    const res = await referral().getMyReferral({});
    return {
      code: res.code,
      invitedCount: Number(res.invitedCount),
      rewardsTotal: Number(res.rewardsTotal),
      pendingXu: Number(res.pendingXu),
      releasedXu: Number(res.releasedXu),
    };
  } catch {
    return {
      code: "",
      invitedCount: 0,
      rewardsTotal: 0,
      pendingXu: 0,
      releasedXu: 0,
    };
  }
}

export async function redeemReferral(code: string): Promise<void> {
  await referral().redeemReferral({ code: code.trim() });
}

export async function listReferralRewards(): Promise<ViewReferralReward[]> {
  try {
    const res = await referral().listReferralRewards({
      page: { pageSize: 50 },
    });
    return res.rewards.map(mapReward);
  } catch {
    return [];
  }
}
