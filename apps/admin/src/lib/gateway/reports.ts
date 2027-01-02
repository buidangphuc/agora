/**
 * Report calls over the Gateway's EngagementService.
 * server-only; never throws and never returns an error message (it could carry
 * upstream addresses).
 */
import { wordsOf } from "@/lib/gateway/words";
import "server-only";

import {
  type ReportErrorStatus,
  type ReportStatusName,
  type ReportView,
  mapReport,
  reportErrorStatus,
} from "@fe-platform/contract/views/reports";
export type {
  ReportStatusName,
  ReportView,
} from "@fe-platform/contract/views/reports";

import { ReportStatus } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";

import { makeClients } from "./client.js";
import { getToken } from "./session.js";

export type ListReportsResult =
  | { status: "ok"; items: ReportView[]; nextCursor: string }
  | { status: ReportErrorStatus };
export type ResolveReportResult =
  | { status: "ok" }
  | { status: ReportErrorStatus; words?: string };

const PAGE_SIZE = 20;
const TIMEOUT_MS = 5000;

const STATUS_ENUM: Record<ReportStatusName, ReportStatus> = {
  open: ReportStatus.OPEN,
  actioned: ReportStatus.ACTIONED,
  dismissed: ReportStatus.DISMISSED,
};

export async function listReports(
  status: ReportStatusName,
  cursor: string,
): Promise<ListReportsResult> {
  try {
    const { engagement } = makeClients(getToken());
    const res = await engagement.listReports(
      {
        status: STATUS_ENUM[status],
        page: { cursor, pageSize: PAGE_SIZE },
      },
      { timeoutMs: TIMEOUT_MS },
    );
    return {
      status: "ok",
      items: res.reports.map(mapReport),
      nextCursor: res.page?.nextCursor ?? "",
    };
  } catch (err) {
    return reportErrorStatus(err);
  }
}

export async function resolveReport(
  reportId: string,
  outcome: "actioned" | "dismissed",
  note: string,
): Promise<ResolveReportResult> {
  try {
    const { engagement } = makeClients(getToken());
    await engagement.resolveReport(
      { reportId, status: STATUS_ENUM[outcome], resolutionNote: note },
      { timeoutMs: TIMEOUT_MS },
    );
    return { status: "ok" };
  } catch (err) {
    return { ...reportErrorStatus(err), words: wordsOf(err) };
  }
}
