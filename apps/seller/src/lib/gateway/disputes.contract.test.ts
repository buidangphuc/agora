import { createRouterTransport } from "@connectrpc/connect";
import { EngagementService } from "@fe-platform/contract/platform/engagement/v1/engagement_connect";
import {
  DisputeReason,
  DisputeRuling,
  DisputeStatus,
} from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { expect, it, vi } from "vitest";

const wire = vi.hoisted(() => ({ transport: null as unknown }));
vi.mock("server-only", () => ({}));
vi.mock("./session.js", () => ({ getToken: () => "token" }));
vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));

import { listOrderDisputes } from "./disputes";

it("keeps only what a seller reads of a dispute", async () => {
  wire.transport = createRouterTransport(({ service }) => {
    service(EngagementService, {
      listOrderDisputes: () => ({
        disputes: [
          {
            id: "d1",
            returnId: "r1",
            status: DisputeStatus.RESOLVED,
            ruling: DisputeRuling.SELLER_FAVOUR,
            reasonCode: DisputeReason.DAMAGED,
            reason: "Hộp bị móp",
            resolution: "staff note",
            evidenceUrls: ["k1"],
          },
        ],
      }),
    });
  });

  expect(await listOrderDisputes("o1")).toEqual({
    status: "ok",
    disputes: [
      {
        id: "d1",
        returnId: "r1",
        status: "RESOLVED",
        ruling: "SELLER_FAVOUR",
        reasonCode: DisputeReason.DAMAGED,
        reason: "Hộp bị móp",
        createdAt: "",
      },
    ],
  });
});

it("says that the read failed", async () => {
  wire.transport = createRouterTransport(() => {});
  expect(await listOrderDisputes("o1")).toEqual({ status: "unavailable" });
});
