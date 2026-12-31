import type { XuEntryKind } from "@fe-platform/contract/platform/promotion/v1/xu_pb";
import type { ReferralRewardStatus } from "@fe-platform/contract/platform/referral/v1/referral_pb";
import { describe, expect, it, vi } from "vitest";

const rpc = vi.hoisted(() => ({
  listReferralRewards: vi.fn(),
  listMyXuEntries: vi.fn(),
}));

vi.mock("@connectrpc/connect", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@connectrpc/connect")>()),
  createPromiseClient: () => rpc,
}));
vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => ({}),
}));
vi.mock("./session.js", () => ({
  getToken: () => "t",
  SESSION_COOKIE: "session",
}));

import { listReferralRewards } from "./referral.js";
import { listMyXuEntries } from "./xu.js";

describe("values that this build does not know", () => {
  it("does not read an unknown referral reward as pending", async () => {
    rpc.listReferralRewards.mockResolvedValue({
      rewards: [{ id: "r1", amount: 1n, status: 99 as ReferralRewardStatus }],
    });
    const [reward] = await listReferralRewards();
    expect(reward.status).toBe("UNKNOWN");
  });

  it("does not read an unknown xu entry as another change", async () => {
    rpc.listMyXuEntries.mockResolvedValue({
      entries: [{ id: "x1", kind: 99 as XuEntryKind, amountXu: 1n }],
    });
    const res = await listMyXuEntries("");
    expect(res.entries[0].kind).toBe("UNKNOWN");
  });
});
