"use client";

import { useState } from "react";

import { formatVnSeconds } from "@/domain/dateTime";
import { moderationReasonText } from "@fe-platform/contract/views/moderation";
import { Button } from "@fe-platform/ui/adapters/Button";
import { LinkButton } from "@fe-platform/ui/adapters/LinkButton";

import { CloseReportDialog } from "./CloseReportDialog";
import { ModerateDialog } from "./ModerateDialog";
import type { ReportItem } from "./ReportsView";
import { reviewsHref } from "./domain/reviewParams";

const STATUS_LABEL: Record<ReportItem["status"], string> = {
  open: "Đang mở",
  actioned: "Đã xử lý",
  dismissed: "Đã bác bỏ",
  unknown: "Không xác định",
};

export function ReportRow({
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
    <tr className="align-top">
      <td className="p-2">{report.listingId}</td>
      <td className="p-2">{moderationReasonText(report.reason)}</td>
      <td className="p-2">{report.note}</td>
      <td className="p-2">{report.reporterId}</td>
      <td className="p-2">{formatVnSeconds(report.createdAt)}</td>
      <td className="p-2">{STATUS_LABEL[report.status]}</td>
      <td className="p-2">
        <div className="flex items-center gap-2">
          {removed ? (
            <span className="text-sm text-text-secondary">
              Tin đăng đã bị gỡ
            </span>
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
      </td>
    </tr>
  );
}
