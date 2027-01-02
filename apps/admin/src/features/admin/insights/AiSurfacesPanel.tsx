import type { ReportResult } from "@/lib/gateway/insights";
import type { GetAiSurfaceReportResponse } from "@fe-platform/contract/platform/analytics/v1/analytics_pb";
import { Table } from "@fe-platform/ui/adapters/Table";

import {
  NO_DATA,
  Note,
  RangeSelect,
  Report,
  type ReportChoices,
  ReportForm,
  UNAVAILABLE_TEXT,
  num,
  pct,
} from "./format";

type Row = GetAiSurfaceReportResponse["rows"][number];

function share(part: bigint, shown: bigint): string {
  if (shown <= 0n) return NO_DATA;
  return pct(Number(part) / Number(shown));
}

export function AiSurfacesPanel({
  result,
  rangeDays,
  keep,
}: {
  result: ReportResult<GetAiSurfaceReportResponse>;
  rangeDays: 7 | 14 | 30;
  keep?: ReportChoices;
}) {
  return (
    <Report testId="insights_ai_surfaces" title="Gợi ý của AI">
      <ReportForm keep={keep} own={["range"]}>
        <RangeSelect rangeDays={rangeDays} />
      </ReportForm>
      {result.status === "ok" ? (
        <Table<Row>
          caption="Gợi ý của AI theo bề mặt"
          dataSource={result.data.rows}
          rowKey={(r, i) => `${r.surface}|${r.modelVersion}|${i}`}
          columns={[
            { key: "surface", title: "Bề mặt", dataIndex: "surface" },
            {
              key: "model",
              title: "Phiên bản mô hình",
              dataIndex: "modelVersion",
            },
            { key: "shown", title: "Đã hiện", render: (r) => num(r.shown) },
            {
              key: "accepted",
              title: "Chấp nhận",
              render: (r) => num(r.accepted),
            },
            { key: "edited", title: "Đã sửa", render: (r) => num(r.edited) },
            {
              key: "dismissed",
              title: "Bỏ qua",
              render: (r) => num(r.dismissed),
            },
            {
              key: "acceptedShare",
              title: "Tỷ lệ chấp nhận",
              render: (r) => share(r.accepted, r.shown),
            },
            {
              key: "dismissedShare",
              title: "Tỷ lệ bỏ qua",
              render: (r) => share(r.dismissed, r.shown),
            },
          ]}
        />
      ) : result.status === "empty" ? (
        <Note>Chưa có tương tác AI trong khoảng này</Note>
      ) : (
        <Note>{UNAVAILABLE_TEXT}</Note>
      )}
    </Report>
  );
}
