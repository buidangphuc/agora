import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { ReferralService } from "@fe-platform/contract/platform/referral/v1/referral_connect";
import {
  GetMyReferralResponse,
  RedeemReferralResponse,
} from "@fe-platform/contract/platform/referral/v1/referral_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { getMyReferral, redeemReferral } from "./referral.js";

it("redeemReferral then getMyReferral", async () => {
  const redeemed: string[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(ReferralService, {
      redeemReferral: (req) => {
        redeemed.push(req.code);
        return new RedeemReferralResponse();
      },
      getMyReferral: () =>
        new GetMyReferralResponse({
          code: "REFAAAA1111",
          invitedCount: BigInt(redeemed.length),
          rewardsTotal: 70000n,
          pendingXu: 50000n,
          releasedXu: 20000n,
          redeemMaxAccountAgeSeconds: 604800n,
        }),
    });
  });

  await redeemReferral(" REFAAAA1111 ");
  expect(redeemed).toEqual(["REFAAAA1111"]);
  await expect(getMyReferral()).resolves.toEqual({
    code: "REFAAAA1111",
    invitedCount: 1,
    rewardsTotal: 70000,
    pendingXu: 50000,
    releasedXu: 20000,
    redeemMaxAccountAgeSeconds: 604800,
  });
});
