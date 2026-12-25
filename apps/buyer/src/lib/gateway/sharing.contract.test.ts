import { Timestamp } from "@bufbuild/protobuf";
import { Code, ConnectError, createRouterTransport } from "@connectrpc/connect";
import { ShareTargetType } from "@fe-platform/contract/platform/sharing/v1/sharing_pb";
import { expect, it, vi } from "vitest";

import { SharingService } from "@fe-platform/contract/platform/sharing/v1/sharing_connect";
import {
  type CreateShareLinkRequest,
  CreateShareLinkResponse,
  DeleteShareLinkResponse,
  ListMyShareLinksResponse,
} from "@fe-platform/contract/platform/sharing/v1/sharing_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import {
  createShareLink,
  deleteShareLink,
  listMyShareLinks,
} from "./sharing.js";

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

it("listMyShareLinks and deleteShareLink round trip", async () => {
  const seen: unknown[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(SharingService, {
      listMyShareLinks: (req) => {
        seen.push(req.toJson());
        return new ListMyShareLinksResponse({
          links: [
            {
              shortCode: "abC123",
              targetKind: ShareTargetType.SHOP,
              targetId: "s1",
              clickCount: 7n,
              createdAt: new Timestamp({ seconds: 1795118400n }),
            },
          ],
          page: { nextCursor: "20" },
        });
      },
      deleteShareLink: (req) => {
        seen.push(req.toJson());
        return new DeleteShareLinkResponse();
      },
    });
  });

  await expect(listMyShareLinks("10")).resolves.toEqual({
    links: [
      {
        shortCode: "abC123",
        target: ShareTargetType.SHOP,
        targetId: "s1",
        clickCount: 7,
        createdAt: "20/11/2026",
      },
    ],
    nextCursor: "20",
  });
  await deleteShareLink("abC123");
  expect(seen).toEqual([
    { page: { cursor: "10", pageSize: 20 } },
    { shortCode: "abC123" },
  ]);
});

it("listMyShareLinks answers null when the read fails", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(SharingService, {
      listMyShareLinks: () => {
        throw new ConnectError("down", Code.Unavailable);
      },
    });
  });
  await expect(listMyShareLinks("")).resolves.toBeNull();
});
