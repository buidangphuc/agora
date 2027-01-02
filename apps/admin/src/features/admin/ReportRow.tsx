"use client";

import { formatVnSeconds } from "@/domain/dateTime";
import { reportMeaning } from "@/domain/statusMeaning";
import { labelOf } from "@fe-platform/contract/views/labels";
import { moderationReasonText } from "@fe-platform/contract/views/moderation";
import { StatusTag } from "@fe-platform/ui/adapters/StatusTag";
import type { TableColumn } from "@fe-platform/ui/adapters/Table";
import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";

import { CloseReportDialog } from "./CloseReportDialog";
import { ModerateDialog } from "./ModerateDialog";
import type { ReportItem } from "./ReportsView";
import { reviewsHref } from "./domain/reviewParams";

export const REPORT_COLUMNS: TableColumn<ReportItem>[] = [
  { key: "listing", title: "Tin đăng", dataIndex: "listingId" },
  {
    key: "reason",
    title: "Lý do",
    render: (r) => moderationReasonText(r.reason),
  },
  { key: "note", title: "Ghi chú", dataIndex: "note" },
  { key: "reporter", title: "Người báo cáo", dataIndex: "reporterId" },
  {
    key: "created",
    title: "Báo cáo lúc",
    render: (r) => formatVnSeconds(r.createdAt),
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (r) => (
      <StatusTag meaning={reportMeaning(r.status)}>
        {labelOf("reportStatus", r.status)}
      </StatusTag>
    ),
  },
];

export function ReportActions({
  report,
  canDecideListing,
  canClose,
  canViewReviews,
}: {
  report: ReportItem;
  canDecideListing: boolean;
  canClose: boolean;
  canViewReviews: boolean;
}) {
  const [moderate, setModerate] = useState(false);
  const [close, setClose] = useState(false);
  const [removed, setRemoved] = useState(false);
  const known = report.status !== "unknown";
  return (
    <>
      <div className="flex items-center gap-2">
        {removed ? (
          <span className="text-sm text-text-secondary">Tin đăng đã bị gỡ</span>
        ) : known && canDecideListing ? (
          <Button size="xs" onClick={() => setModerate(true)}>
            Xử lý tin đăng
          </Button>
        ) : null}
        {canViewReviews ? (
          <LinkButton href={reviewsHref(report.listingId)} size="sm">
            Xem đánh giá
          </LinkButton>
        ) : null}
        {known && canClose ? (
          <Button size="xs" variant="outline" onClick={() => setClose(true)}>
            Đóng báo cáo
          </Button>
        ) : null}
      </div>
      {canDecideListing ? (
        <ModerateDialog
          listingId={report.listingId}
          isOpen={moderate}
          onClose={() => setModerate(false)}
          onResult={(res) => {
            if (!res.ok && res.code === "not_found") {
              setRemoved(true);
              setModerate(false);
            }
          }}
        />
      ) : null}
      {canClose ? (
        <CloseReportDialog
          reportId={report.id}
          isOpen={close}
          onClose={() => setClose(false)}
        />
      ) : null}
    </>
  );
}
