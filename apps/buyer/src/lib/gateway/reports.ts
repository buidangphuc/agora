/**
 * Report calls over the Gateway's EngagementService.
 * server-only; never throws and never returns an error message (it could carry
 * upstream addresses).
 */
import "server-only";

import {
  type ReportErrorStatus,
  type ReportView,
  mapReport,
  reportErrorStatus,
} from "@fe-platform/contract/views/reports";
export type {
  ReportStatusName,
  ReportView,
} from "@fe-platform/contract/views/reports";

import { ReportTargetType } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export type CreateReportResult =
  | { status: "ok"; report: ReportView }
  | { status: ReportErrorStatus };

const TIMEOUT_MS = 5000;

export async function createReport(
  listingId: string,
  reasonCode: string,
  note: string,
): Promise<CreateReportResult> {
  try {
    const { engagement } = makeClients(getToken());
    const res = await engagement.createReport(
      {
        targetType: ReportTargetType.LISTING,
        targetId: listingId,
        reasonCode,
        note,
      },
      { timeoutMs: TIMEOUT_MS },
    );
    if (!res.report) return { status: "unavailable" };
    return { status: "ok", report: mapReport(res.report) };
  } catch (err) {
    return reportErrorStatus(err);
  }
}
