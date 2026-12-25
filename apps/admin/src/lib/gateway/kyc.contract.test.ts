import { Timestamp } from "@bufbuild/protobuf";
import { createRouterTransport } from "@connectrpc/connect";
import {
  KycDocumentType,
  KycRejectReason,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";
import { expect, it, vi } from "vitest";

import { VerificationService } from "@fe-platform/contract/platform/verification/v1/verification_connect";
import {
  type ListKycSubmissionsRequest,
  ListKycSubmissionsResponse,
  VerificationStatus,
} from "@fe-platform/contract/platform/verification/v1/verification_pb";

const wire = vi.hoisted(() => ({ transport: {} as unknown }));

vi.mock("@connectrpc/connect-node", () => ({
  createConnectTransport: () => wire.transport,
}));
vi.mock("./session.js", () => ({ getToken: () => "test-token" }));

import { listKycSubmissions } from "./kyc.js";

it("listKycSubmissions reads a generated response", async () => {
  const requests: ListKycSubmissionsRequest[] = [];
  const submission = (id: string, documentCount: number, at: string) => ({
    id,
    userId: `user-${id}`,
    documentType: KycDocumentType.NATIONAL_ID,
    status: VerificationStatus.PENDING,
    documentCount,
    createdAt: Timestamp.fromDate(new Date(at)),
  });
  wire.transport = createRouterTransport(({ service }) => {
    service(VerificationService, {
      listKycSubmissions: (req) => {
        requests.push(req);
        return new ListKycSubmissionsResponse({
          submissions: [
            submission("k3", 2, "2026-10-12T05:00:00.000Z"),
            submission("k1", 1, "2026-10-13T05:00:00.000Z"),
            submission("k2", 3, "2026-10-14T05:00:00.000Z"),
          ],
          page: { nextCursor: "c2" },
        });
      },
    });
  });

  const view = (id: string, documentCount: number, createdAt: string) => ({
    id,
    userId: `user-${id}`,
    documentType: KycDocumentType.NATIONAL_ID,
    status: "PENDING",
    documentCount,
    rejectReason: KycRejectReason.UNSPECIFIED,
    createdAt,
    reviewedAt: "",
  });
  await expect(listKycSubmissions("PENDING", "")).resolves.toEqual({
    status: "ok",
    items: [
      view("k3", 2, "2026-10-12T05:00:00.000Z"),
      view("k1", 1, "2026-10-13T05:00:00.000Z"),
      view("k2", 3, "2026-10-14T05:00:00.000Z"),
    ],
    nextCursor: "c2",
  });
  expect(requests.map((r) => r.toJson())).toEqual([
    { status: "VERIFICATION_STATUS_PENDING", page: { pageSize: 20 } },
  ]);
});
