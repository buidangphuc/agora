"use client";

import type { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import NextLink from "next/link";

import { Link } from "@fe-platform/ui/adapters/Link";

import { ReportRow } from "./ReportRow";
import type { CasesStatus } from "./domain/casesParams";

export interface ReportItem {
  id: string;
  listingId: string;
  reason: ModerationReason;
  note: string;
  reporterId: string;
  status: "open" | "actioned" | "dismissed" | "unknown";
  createdAt: string;
  resolutionNote: string;
}

const FILTERS: [CasesStatus, string][] = [
  ["OPEN", "Đang mở"],
  ["ACTIONED", "Đã xử lý"],
  ["DISMISSED", "Đã bác bỏ"],
];
const HEADERS = [
  "Tin đăng",
  "Lý do",
  "Ghi chú",
  "Người báo cáo",
  "Báo cáo lúc",
  "Trạng thái",
  "Thao tác",
];

export function ReportsView({
  reports,
  nextCursor,
  status,
}: {
  reports: ReportItem[];
  nextCursor: string;
  status: CasesStatus;
}) {
  return (
    <div className="mx-auto max-w-6xl p-6">
      <div className="flex gap-3 text-sm">
        {FILTERS.map(([s, label]) => (
          <NextLink
            key={s}
            href={`/admin/cases?tab=reports&status=${s}`}
            aria-current={s === status ? "true" : undefined}
            className={s === status ? "font-semibold" : "text-text-secondary"}
          >
            {label}
          </NextLink>
        ))}
      </div>
      {reports.length === 0 ? (
        <p className="mt-4 text-sm text-text-secondary">Không có báo cáo nào</p>
      ) : (
        <table className="mt-4 w-full text-left text-sm">
          <thead>
            <tr>
              {HEADERS.map((h) => (
                <th key={h} scope="col" className="p-2">
                  {h}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {reports.map((r) => (
              <ReportRow key={r.id} report={r} />
            ))}
          </tbody>
        </table>
      )}
      {nextCursor ? (
        <span className="mt-4 inline-block text-sm text-text-secondary">
          <Link
            href={`/admin/cases?tab=reports&status=${status}&cursor=${encodeURIComponent(nextCursor)}`}
            variant="subtle"
          >
            Trang sau
          </Link>
        </span>
      ) : null}
    </div>
  );
}
