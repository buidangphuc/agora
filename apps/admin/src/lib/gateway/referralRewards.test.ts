import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import {
  ReferralHoldSignal,
  ReferralRewardResolution,
  ReferralRewardStatus,
} from "@fe-platform/contract/platform/referral/v1/referral_pb";

import { makeClients } from "./client.js";
import { listHeldRewards, resolveHeldReward } from "./referralRewards.js";

vi.mock("./client.js", () => ({ makeClients: vi.fn() }));
vi.mock("./session.js", () => ({ getToken: vi.fn(() => "test-token") }));

const referral = { listHeldRewards: vi.fn(), resolveHeldReward: vi.fn() };

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(makeClients).mockReturnValue({ referral } as never);
});

describe("listHeldRewards", () => {
  it("maps a reward with its signals and decision", async () => {
    referral.listHeldRewards.mockResolvedValue({
      rewards: [
        {
          rewardId: "r1",
          referrerId: "u1",
          refereeId: "u2",
          orderId: "o1",
          sellerId: "u1",
          orderTotal: 9000n,
          amountXu: 10000n,
          status: ReferralRewardStatus.VOID,
          signals: [
            ReferralHoldSignal.SELF_SHOP,
            ReferralHoldSignal.SAME_SHOP,
            ReferralHoldSignal.SIGNUP_BURST,
            ReferralHoldSignal.SMALL_ORDER,
            99,
          ],
          createdAt: new Timestamp({ seconds: 1795118400n }),
          resolution: ReferralRewardResolution.VOID,
          resolvedBy: "admin-1",
          resolvedAt: new Timestamp({ seconds: 1795118460n }),
          note: "Tự mua",
        },
      ],
      page: { nextCursor: "20" },
    });
    await expect(listHeldRewards("VOID", "0")).resolves.toEqual({
      status: "ok",
      nextCursor: "20",
      rows: [
        {
          id: "r1",
          referrerId: "u1",
          refereeId: "u2",
          orderId: "o1",
          sellerId: "u1",
          orderTotal: 9000,
          amountXu: 10000,
          status: "VOID",
          signals: [
            "SELF_SHOP",
            "SAME_SHOP",
            "SIGNUP_BURST",
            "SMALL_ORDER",
            "UNKNOWN",
          ],
          createdAt: "2026-11-19T20:00:00.000Z",
          resolution: "VOID",
          resolvedBy: "admin-1",
          resolvedAt: "2026-11-19T20:01:00.000Z",
          note: "Tự mua",
        },
      ],
    });
    expect(referral.listHeldRewards.mock.calls[0][0]).toEqual({
      status: ReferralRewardStatus.VOID,
      page: { cursor: "0", pageSize: 20 },
    });
  });

  it("keeps the backend text out of a failure", async () => {
    referral.listHeldRewards.mockRejectedValue(
      new ConnectError("referral:50062 refused", Code.Unavailable),
    );
    await expect(listHeldRewards("HELD", "")).resolves.toEqual({
      status: "unavailable",
    });
  });
});

describe("resolveHeldReward", () => {
  it("sends the decision and its note", async () => {
    referral.resolveHeldReward.mockResolvedValue({});
    await expect(resolveHeldReward("r1", "RELEASE", "ok")).resolves.toBe("ok");
    expect(referral.resolveHeldReward.mock.calls[0][0]).toEqual({
      rewardId: "r1",
      resolution: ReferralRewardResolution.RELEASE,
      note: "ok",
    });
  });

  it.each([
    [Code.Unauthenticated, "unauthenticated"],
    [Code.PermissionDenied, "forbidden"],
    [Code.NotFound, "not_found"],
    [Code.FailedPrecondition, "failed_precondition"],
    [Code.InvalidArgument, "invalid"],
    [Code.Unavailable, "unavailable"],
    [Code.Internal, "unavailable"],
  ])("maps the code %s to %s", async (code, status) => {
    referral.resolveHeldReward.mockRejectedValue(new ConnectError("x", code));
    await expect(resolveHeldReward("r1", "VOID", "ok")).resolves.toBe(status);
  });
});
