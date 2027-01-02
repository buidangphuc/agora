import type { ExperimentResult } from "@/lib/gateway/insights";
import type { GetExperimentReadoutResponse } from "@fe-platform/contract/platform/analytics/v1/analytics_pb";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Table } from "@fe-platform/ui/adapters/Table";

import {
  Note,
  RangeSelect,
  Report,
  type ReportChoices,
  ReportForm,
  UNAVAILABLE_TEXT,
  num,
  pct,
} from "./format";

type Variant = GetExperimentReadoutResponse["variants"][number];

function Body({
  result,
}: {
  result: ExperimentResult<GetExperimentReadoutResponse>;
}) {
  switch (result.status) {
    case "ok":
      return (
        <>
          <Note>Cửa sổ chuyển đổi: {result.data.windowDays} ngày</Note>
          <Table<Variant>
            caption="Kết quả thử nghiệm theo nhóm"
            dataSource={result.data.variants}
            rowKey="variant"
            columns={[
              { key: "variant", title: "Nhóm", dataIndex: "variant" },
              {
                key: "exposed",
                title: "Đã thấy",
                render: (v) => num(v.exposed),
              },
              {
                key: "converted",
                title: "Chuyển đổi",
                render: (v) => num(v.converted),
              },
              { key: "rate", title: "Tỷ lệ", render: (v) => pct(v.rate) },
              {
                key: "interval",
                title: "Khoảng tin cậy",
                render: (v) => `${pct(v.ciLow)} – ${pct(v.ciHigh)}`,
              },
            ]}
          />
        </>
      );
    case "no_flag":
      return <Note>Nhập mã thử nghiệm để xem kết quả</Note>;
    case "bad_flag":
      return <Note>Mã thử nghiệm không hợp lệ</Note>;
    case "empty":
      return <Note>Chưa có lượt hiển thị cho mã này</Note>;
    case "invalid":
      return <Note>Tham số không hợp lệ</Note>;
    default:
      return <Note>{UNAVAILABLE_TEXT}</Note>;
  }
}

export function ExperimentsPanel({
  result,
  flag,
  rangeDays,
  keep,
}: {
  result: ExperimentResult<GetExperimentReadoutResponse>;
  flag: string;
  rangeDays: 7 | 14 | 30;
  keep?: ReportChoices;
}) {
  return (
    <Report testId="insights_experiments" title="Thử nghiệm">
      <ReportForm keep={keep} own={["flag", "range"]}>
        <Input
          key={flag}
          label="Mã thử nghiệm"
          name="flag"
          defaultValue={flag}
        />
        <RangeSelect rangeDays={rangeDays} />
      </ReportForm>
      <Body result={result} />
    </Report>
  );
}
