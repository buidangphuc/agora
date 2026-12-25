import { Timestamp } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import { expect, it, vi } from "vitest";

import { AuditService } from "@fe-platform/contract/platform/audit/v1/audit_connect";
import {
  type QueryAuditLogRequest,
  QueryAuditLogResponse,
} from "@fe-platform/contract/platform/audit/v1/audit_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { queryAuditLog } from "./audit.js";

it("queryAuditLog reads a generated QueryAuditLogResponse", async () => {
  const requests: QueryAuditLogRequest[] = [];
  wire.transport = createRouterTransport(({ service }) => {
    service(AuditService, {
      queryAuditLog: (req) => {
        requests.push(req);
        return new QueryAuditLogResponse({
          events: [
            {
              id: "e2",
              actorId: "admin-1",
              action: "listing.reject",
              targetType: "listing",
              targetId: "l1",
              metadata: { reason: "counterfeit", request_id: "r2" },
              createdAt: Timestamp.fromDate(
                new Date("2026-10-14T05:00:01.500Z"),
              ),
            },
            {
              id: "e1",
              actorId: "admin-1",
              action: "user.ban",
              targetType: "user",
              targetId: "u1",
              createdAt: Timestamp.fromDate(
                new Date("2026-10-14T05:00:00.000Z"),
              ),
            },
          ],
          page: { nextCursor: "20", total: 25n },
        });
      },
    });
  });

  await expect(
    queryAuditLog(
      {
        targetType: "",
        targetId: "",
        actorId: "admin-1",
        action: "",
        createdAfter: new Date("2026-10-13T17:00:00.000Z"),
      },
      "0",
    ),
  ).resolves.toEqual({
    status: "ok",
    nextCursor: "20",
    events: [
      {
        id: "e2",
        actorId: "admin-1",
        action: "listing.reject",
        targetType: "listing",
        targetId: "l1",
        createdAt: "2026-10-14T05:00:01.500Z",
        metadata: { reason: "counterfeit", request_id: "r2" },
      },
      {
        id: "e1",
        actorId: "admin-1",
        action: "user.ban",
        targetType: "user",
        targetId: "u1",
        createdAt: "2026-10-14T05:00:00.000Z",
        metadata: {},
      },
    ],
  });
  expect(requests.map((r) => r.toJson())).toEqual([
    {
      targetId: "",
      actorId: "admin-1",
      action: "",
      createdAfter: "2026-10-13T17:00:00Z",
      page: { cursor: "0", pageSize: 20 },
    },
  ]);
});
