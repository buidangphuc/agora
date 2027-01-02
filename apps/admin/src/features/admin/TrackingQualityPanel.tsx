import React from "react";

import { formatVnSeconds } from "@/domain/dateTime";
import { Badge } from "@fe-platform/ui/adapters/Badge";
import { Card, CardHeader, CardTitle } from "@fe-platform/ui/adapters/Card";
import { Descriptions } from "@fe-platform/ui/adapters/Descriptions";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { trackingReasonText, trackingStatusText } from "./domain/codeLabels";

// The `tracking_quality` section of GET /api/admin/metrics (the analytics service
// GetTrackingQualityReport over the last 24h, via the gateway). Null means
// the analytics service could not be reached: the panel then says so and shows no
// counts, never zeros.

export interface TrackingQualityType {
  event_type: string;
  events: number;
  visitors: number;
  /** 0..1; only meaningful when `listing_scoped`. */
  missing_listing_ratio: number;
  listing_scoped: boolean;
}

export interface TrackingQuality {
  status: "OK" | "DEGRADED";
  reasons: string[];
  last_ingested_at: string | null;
  lag_p50_seconds: number;
  lag_p95_seconds: number;
  decode_failures: number;
  duplicates_skipped: number;
  types: TrackingQualityType[];
}

const NO_DATA = "—";

function count(v: number | null | undefined): string {
  if (typeof v !== "number" || !Number.isFinite(v)) return NO_DATA;
  // Fixed locale: the server render and the browser must format identically.
  return v.toLocaleString("en-US");
}

function seconds(v: number | null | undefined): string {
  if (typeof v !== "number" || !Number.isFinite(v)) return NO_DATA;
  return `${v.toFixed(1)} s`;
}

function percent(v: number | null | undefined): string {
  if (typeof v !== "number" || !Number.isFinite(v)) return NO_DATA;
  return `${(v * 100).toFixed(1)}%`;
}

/** YYYY-MM-DD HH:MM:SS in Vietnam time of an RFC 3339 timestamp, or a dash. */
function stamp(ts: string | null | undefined): string {
  return ts && !Number.isNaN(Date.parse(ts))
    ? `${formatVnSeconds(ts)} (UTC+7)`
    : NO_DATA;
}

const COLUMNS: TableColumn<TrackingQualityType>[] = [
  {
    key: "event_type",
    title: "Loại sự kiện",
    render: (t) => <span className="font-mono">{t.event_type}</span>,
  },
  {
    key: "events",
    title: "Sự kiện",
    align: "right",
    render: (t) => count(t.events),
  },
  {
    key: "visitors",
    title: "Khách",
    align: "right",
    render: (t) => count(t.visitors),
  },
  {
    key: "missing_listing_ratio",
    title: "Tỷ lệ thiếu mã tin",
    align: "right",
    render: (t) =>
      t.listing_scoped ? percent(t.missing_listing_ratio) : NO_DATA,
  },
];

export function TrackingQualityPanel({
  quality,
}: {
  quality: TrackingQuality | null | undefined;
}) {
  if (!quality) {
    return (
      <div className="mt-6">
        <Card data-testid="tracking-quality-panel">
          <CardHeader>
            <CardTitle>Chất lượng dữ liệu theo dõi</CardTitle>
          </CardHeader>
          <Empty description="Chưa xem được chất lượng dữ liệu theo dõi (không kết nối được analytics)." />
        </Card>
      </div>
    );
  }

  const ok = quality.status === "OK";
  const reasons = quality.reasons ?? [];
  const types = quality.types ?? [];

  return (
    <div className="mt-6">
      <Card data-testid="tracking-quality-panel">
        <CardHeader>
          <CardTitle>Chất lượng dữ liệu theo dõi</CardTitle>
          <Badge
            data-testid="tracking-quality-status"
            variant={ok ? "success" : "danger"}
            pill
          >
            {trackingStatusText(quality.status)}
          </Badge>
        </CardHeader>
        <div className="space-y-4 p-5">
          {!ok && (
            <ul
              data-testid="tracking-quality-reasons"
              className="flex flex-wrap gap-2"
            >
              {reasons.map((r) => (
                <li key={r}>
                  <Badge variant="warning">{trackingReasonText(r)}</Badge>
                </li>
              ))}
            </ul>
          )}
          <Descriptions
            column={3}
            items={[
              {
                key: "last",
                label: "Ghi nhận gần nhất",
                children: stamp(quality.last_ingested_at),
              },
              {
                key: "p50",
                label: "Độ trễ p50",
                children: seconds(quality.lag_p50_seconds),
              },
              {
                key: "p95",
                label: "Độ trễ p95",
                children: seconds(quality.lag_p95_seconds),
              },
              {
                key: "decode",
                label: "Lỗi giải mã",
                children: count(quality.decode_failures),
              },
              {
                key: "dup",
                label: "Bản trùng đã bỏ",
                children: count(quality.duplicates_skipped),
              },
            ]}
          />
          <Table
            caption="Sự kiện theo dõi theo loại trong 24 giờ qua"
            columns={COLUMNS}
            dataSource={types}
            rowKey="event_type"
            emptyText="Không có sự kiện theo dõi nào trong 24 giờ qua."
            rowProps={(t) => ({
              "data-testid": `tracking-quality-row-${t.event_type}`,
            })}
          />
        </div>
      </Card>
    </div>
  );
}
