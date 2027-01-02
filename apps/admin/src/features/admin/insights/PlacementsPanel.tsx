import type { ReportResult } from "@/lib/gateway/insights";
import type {
  GetRecommendationPerformanceResponse,
  GetSearchPerformanceResponse,
} from "@fe-platform/contract/platform/analytics/v1/analytics_pb";
import { NativeSelect } from "@fe-platform/ui";
import { Table } from "@fe-platform/ui/adapters/Table";

import {
  Note,
  Report,
  type ReportChoices,
  ReportForm,
  UNAVAILABLE_TEXT,
  num,
  pct,
} from "./format";

type Rows = GetSearchPerformanceResponse["rows"];
type Row = Rows[number];

function span(h: number): string {
  return h % 24 === 0 && h > 24 ? `${h / 24} ngày` : `${h} giờ`;
}

function PerfTable({ caption, rows }: { caption: string; rows: Rows }) {
  return (
    <Table<Row>
      caption={caption}
      dataSource={rows}
      rowKey={(r, i) => `${r.placementId}|${r.modelVersion}|${i}`}
      columns={[
        { key: "placement", title: "Vị trí", dataIndex: "placementId" },
        { key: "model", title: "Phiên bản mô hình", dataIndex: "modelVersion" },
        {
          key: "impressions",
          title: "Lượt hiện",
          render: (r) => num(r.impressions),
        },
        {
          key: "items",
          title: "Lượt hiện sản phẩm",
          render: (r) => num(r.itemImpressions),
        },
        { key: "clicks", title: "Lượt bấm", render: (r) => num(r.clicks) },
        {
          key: "carts",
          title: "Thêm vào giỏ",
          render: (r) => num(r.addToCarts),
        },
        {
          key: "purchases",
          title: "Lượt mua",
          render: (r) => num(r.purchases),
        },
        { key: "ctr", title: "Tỷ lệ bấm", render: (r) => pct(r.ctr) },
        {
          key: "conversion",
          title: "Tỷ lệ chuyển đổi",
          render: (r) => pct(r.conversionRate),
        },
      ]}
    />
  );
}

function Block<T extends { rows: Rows }>({
  title,
  result,
  extra,
}: {
  title: string;
  result: ReportResult<T>;
  extra?: (d: T) => React.ReactNode;
}) {
  return (
    <section className="space-y-2">
      <h3 className="text-sm font-semibold text-text-primary">{title}</h3>
      {result.status === "ok" ? (
        <>
          <PerfTable caption={title} rows={result.data.rows} />
          {extra?.(result.data)}
        </>
      ) : result.status === "empty" ? (
        <Note>Chưa có dữ liệu trong khoảng này</Note>
      ) : (
        <Note>{UNAVAILABLE_TEXT}</Note>
      )}
    </section>
  );
}

export function PlacementsPanel({
  recommendation,
  search,
  windowHours,
  keep,
}: {
  recommendation: ReportResult<GetRecommendationPerformanceResponse>;
  search: ReportResult<GetSearchPerformanceResponse>;
  windowHours: 24 | 72 | 168;
  keep?: ReportChoices;
}) {
  return (
    <Report testId="insights_placements" title="Vị trí gợi ý và tìm kiếm">
      <ReportForm keep={keep} own={["window"]}>
        <NativeSelect
          key={windowHours}
          label="Khoảng thời gian"
          name="window"
          defaultValue={String(windowHours)}
          options={[
            { value: "24", label: "24 giờ" },
            { value: "72", label: "3 ngày" },
            { value: "168", label: "7 ngày" },
          ]}
        />
      </ReportForm>
      <Note>Khoảng hiển thị: {span(windowHours)}</Note>
      <Block
        title="Gợi ý"
        result={recommendation}
        extra={(d) =>
          d.fallback.length > 0 ? (
            <ul className="text-sm text-text-secondary">
              {d.fallback.map((f) => (
                <li key={f.placementId}>
                  {f.placementId}: dự phòng {pct(f.fallbackShare)}
                </li>
              ))}
            </ul>
          ) : null
        }
      />
      <Block title="Tìm kiếm" result={search} />
    </Report>
  );
}
