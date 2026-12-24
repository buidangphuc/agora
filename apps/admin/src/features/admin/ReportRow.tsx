"use client";

import { useState } from "react";

import { LinkButton } from "@/components/LinkButton";
import { formatVnSeconds } from "@/domain/dateTime";
import { Button } from "@fe-platform/ui/adapters/Button";

import { CloseReportDialog } from "./CloseReportDialog";
import { ModerateDialog } from "./ModerateDialog";
import type { ReportItem } from "./ReportsView";
import { reviewsHref } from "./domain/reviewParams";

const REASON_LABEL: Record<string, string> = {
  prohibited_item: "Hàng cấm",
  counterfeit: "Hàng giả",
  scam: "Lừa đảo",
  misleading: "Thông tin gây hiểu lầm",
  inappropriate: "Nội dung không phù hợp",
  other: "Khác",
};
const STATUS_LABEL: Record<ReportItem["status"], string> = {
  open: "Đang mở",
  actioned: "Đã xử lý",
  dismissed: "Đã bác bỏ",
};

export function ReportRow({ report }: { report: ReportItem }) {
  const [moderate, setModerate] = useState(false);
  const [close, setClose] = useState(false);
  const [removed, setRemoved] = useState(false);
  return (
    <tr className="align-top">
      <td className="p-2">{report.listingId}</td>
      <td className="p-2">
        {REASON_LABEL[report.reasonCode] ?? report.reasonCode}
      </td>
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
          ) : (
            <Button size="xs" onClick={() => setModerate(true)}>
              Xử lý tin đăng
            </Button>
          )}
          <LinkButton href={reviewsHref(report.listingId)} size="sm">
            Xem đánh giá
          </LinkButton>
          <Button size="xs" variant="outline" onClick={() => setClose(true)}>
            Đóng báo cáo
          </Button>
        </div>
        <ModerateDialog
          listingId={report.listingId}
          isOpen={moderate}
          onClose={() => setModerate(false)}
          onResult={(res) => {
            if (!res.ok && res.error === "Tin đăng không còn tồn tại.") {
              setRemoved(true);
              setModerate(false);
            }
          }}
        />
        <CloseReportDialog
          reportId={report.id}
          isOpen={close}
          onClose={() => setClose(false)}
        />
      </td>
    </tr>
  );
}
