import { Code, ConnectError } from "@connectrpc/connect";
import {
  type Report,
  ReportStatus,
} from "../generated/platform/engagement/v1/engagement_pb";
import type { ModerationReason } from "../generated/platform/listing/v1/listing_pb";

export type ReportStatusName = "open" | "actioned" | "dismissed";

export type ReportErrorStatus =
  | "unauthenticated"
  | "forbidden"
  | "not_found"
  | "failed_precondition"
  | "invalid"
  | "resource_exhausted"
  | "unavailable";

export interface ReportView {
  id: string;
  listingId: string;
  reason: ModerationReason;
  note: string;
  reporterId: string;
  status: ReportStatusName | "unknown";
  /** ISO-8601 UTC. */
  createdAt: string;
  resolutionNote: string;
}

const STATUS_NAMES: Record<ReportStatus, ReportView["status"]> = {
  [ReportStatus.UNSPECIFIED]: "unknown",
  [ReportStatus.OPEN]: "open",
  [ReportStatus.ACTIONED]: "actioned",
  [ReportStatus.DISMISSED]: "dismissed",
};

export function mapReport(r: Report): ReportView {
  return {
    id: r.id,
    listingId: r.targetId,
    reason: r.reason,
    note: r.note,
    reporterId: r.reporterId,
    status: STATUS_NAMES[r.status] ?? "unknown",
    createdAt: r.createdAt?.toDate().toISOString() ?? "",
    resolutionNote: r.resolutionNote,
  };
}

export function reportErrorStatus(err: unknown): { status: ReportErrorStatus } {
  if (err instanceof ConnectError) {
    switch (err.code) {
      case Code.Unauthenticated:
        return { status: "unauthenticated" };
      case Code.PermissionDenied:
        return { status: "forbidden" };
      case Code.NotFound:
        return { status: "not_found" };
      case Code.FailedPrecondition:
        return { status: "failed_precondition" };
      case Code.InvalidArgument:
        return { status: "invalid" };
      case Code.ResourceExhausted:
        return { status: "resource_exhausted" };
    }
  }
  return { status: "unavailable" };
}
