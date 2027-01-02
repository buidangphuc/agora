"use client";

import type { Trail } from "@/domain/cursorTrail";
import { labelOf } from "@/domain/labels";
import type { ModerationReason } from "@fe-platform/contract/platform/listing/v1/listing_pb";
import { Card } from "@fe-platform/ui/adapters/Card";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Table } from "@fe-platform/ui/adapters/Table";

import { REPORT_COLUMNS, ReportActions } from "./ReportRow";
import type { ReportFilter } from "./domain/reportParams";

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

const FILTERS: [ReportFilter, string][] = (
  ["OPEN", "ACTIONED", "DISMISSED"] as const
).map((status) => [status, labelOf("reportStatus", status)]);
export function ReportsView({
  reports,
  nextCursor,
  status,
  canDecideListing,
  canClose,
  canViewReviews,
  cursor = "",
  trail,
}: {
  reports: ReportItem[];
  nextCursor: string;
  status: ReportFilter;
  canDecideListing: boolean;
  canClose: boolean;
  canViewReviews: boolean;
  cursor?: string;
  trail?: Trail;
}) {
  return (
    <div className="mx-auto max-w-6xl p-6">
      <PageHeader app="work" title="Báo cáo vi phạm" />
      <div className="mt-4">
        <FilterBar
          label="Lọc báo cáo"
          filters={FILTERS.map(([id, label]) => ({ id, label }))}
          current={status}
          hrefFor={(id) => `/admin/reports?status=${id}`}
        />
      </div>
      {reports.length === 0 ? (
        <p className="mt-4 text-sm text-text-secondary">Không có báo cáo nào</p>
      ) : (
        <Card>
          <Table<ReportItem>
            caption="Báo cáo vi phạm"
            rowKey="id"
            dataSource={reports}
            columns={[
              ...REPORT_COLUMNS,
              {
                key: "actions",
                title: "Thao tác",
                render: (r) => (
                  <ReportActions
                    report={r}
                    canDecideListing={canDecideListing}
                    canClose={canClose}
                    canViewReviews={canViewReviews}
                  />
                ),
              },
            ]}
          />
        </Card>
      )}
      <Pagination
        pathname={"/admin/reports"}
        params={{ status, cursor, ...trail }}
        nextCursor={nextCursor}
      />
    </div>
  );
}
