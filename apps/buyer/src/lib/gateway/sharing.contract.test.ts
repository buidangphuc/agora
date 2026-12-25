import { createRouterTransport } from "@connectrpc/connect";
import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";
import { expect, it, vi } from "vitest";

import { SharingService } from "@fe-platform/contract/platform/sharing/v1/sharing_connect";
import {
  type CreateShareLinkRequest,
  CreateShareLinkResponse,
} from "@fe-platform/contract/platform/sharing/v1/sharing_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { createShareLink } from "./sharing.js";

it("createShareLink round trip", async () => {
  const requests: CreateShareLinkRequest[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(SharingService, {
      createShareLink: (req) => {
        requests.push(req);
        return new CreateShareLinkResponse({ shortCode: "abC123" });
      },
    });
  });

  await expect(
    createShareLink(ShareTargetType.REFERRAL, "ABC123", {
      utm_source: "referral",
      utm_medium: "copy",
    }),
  ).resolves.toBe("abC123");
  expect(requests.map((r) => r.toJson())).toEqual([
    {
      targetKind: "SHARE_TARGET_TYPE_REFERRAL",
      targetId: "ABC123",
      utm: { utm_source: "referral", utm_medium: "copy" },
    },
  ]);
});
