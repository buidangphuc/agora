import type { ReportResult } from "@/lib/gateway/insights";
import type { GetRetentionCohortsResponse } from "@fe-platform/contract/platform/analytics/v1/analytics_pb";
import type { GetAccountStatsResponse } from "@fe-platform/contract/platform/identity/v1/identity_pb";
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

type Cohort = GetRetentionCohortsResponse["cohorts"][number];

export function RetentionPanel({
  result,
  accounts,
  weeks,
  keep,
}: {
  result: ReportResult<GetRetentionCohortsResponse>;
  accounts: ReportResult<GetAccountStatsResponse>;
  weeks: 4 | 12 | 26;
  keep?: ReportChoices;
}) {
  const created = new Map(
    accounts.status === "ok"
      ? accounts.data.weeks.map((w) => [w.week, Number(w.newAccounts)])
      : [],
  );
  const share = (week: string, size: bigint) => {
    const total = created.get(week);
    return total ? Number(size) / total : undefined;
  };
  return (
    <Report testId="insights_retention" title="Giữ chân người dùng">
      <ReportForm keep={keep} own={["weeks"]}>
        <NativeSelect
          key={weeks}
          label="Số tuần"
          name="weeks"
          defaultValue={String(weeks)}
          options={["4", "12", "26"].map((w) => ({ value: w, label: w }))}
        />
      </ReportForm>
      {result.status === "ok" ? (
        <Table<Cohort>
          caption="Giữ chân theo tuần bắt đầu"
          dataSource={result.data.cohorts}
          rowKey="cohortWeek"
          columns={[
            { key: "week", title: "Tuần bắt đầu", dataIndex: "cohortWeek" },
            {
              key: "size",
              title: "Số người",
              render: (c) => num(c.cohortSize),
            },
            {
              key: "new",
              title: "Tài khoản mới",
              render: (c) => num(created.get(c.cohortWeek)),
            },
            {
              key: "seen",
              title: "Analytics thấy",
              render: (c) => pct(share(c.cohortWeek, c.cohortSize)),
            },
            { key: "d1", title: "Sau 1 ngày", render: (c) => pct(c.d1) },
            { key: "d7", title: "Sau 7 ngày", render: (c) => pct(c.d7) },
            { key: "d30", title: "Sau 30 ngày", render: (c) => pct(c.d30) },
            {
              key: "repeat",
              title: "Mua lại trong 30 ngày",
              render: (c) => pct(c.repeatPurchase30d),
            },
            {
              key: "weekly",
              title: "Hoạt động theo tuần",
              render: (c) => c.weeklyActive.map(pct).join(" · "),
            },
          ]}
        />
      ) : result.status === "empty" ? (
        <Note>Chưa có nhóm đăng ký nào</Note>
      ) : (
        <Note>{UNAVAILABLE_TEXT}</Note>
      )}
    </Report>
  );
}
