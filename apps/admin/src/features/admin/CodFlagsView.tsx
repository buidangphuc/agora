import type { Trail } from "@/domain/cursorTrail";
import { formatVnMinutes } from "@/domain/dateTime";
import { labelOf } from "@/domain/labels";
import { formatMoney } from "@/features/finance/domain/amounts";
import type { CodFlagRow } from "@/lib/gateway/codFlags";
import { Card } from "@fe-platform/ui/adapters/Card";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { CodFlagRowControls } from "./CodFlagRowControls";
import {
  COD_FLAG_FILTERS,
  type CodFlagFilter,
  codFlagShare,
  codFlagsHref,
} from "./domain/codFlagParams";

const sellerColumn = (link: boolean): TableColumn<CodFlagRow> => ({
  key: "seller",
  title: "Người bán",
  render: (f) =>
    link ? (
      <Link
        href={`/admin/users?query=${encodeURIComponent(f.sellerId)}`}
        variant="subtle"
      >
        {f.sellerId}
      </Link>
    ) : (
      <span className="font-mono">{f.sellerId}</span>
    ),
});

const COLUMNS: TableColumn<CodFlagRow>[] = [
  {
    key: "count",
    title: "Đơn hoàn ngoài hệ thống / đơn COD đã giao",
    align: "right",
    render: (f) => (
      <span className="whitespace-nowrap tabular-nums">
        {f.settled} / {f.delivered}
      </span>
    ),
  },
  {
    key: "share",
    title: "Tỷ lệ",
    align: "right",
    render: (f) => codFlagShare(f.settled, f.delivered),
  },
  {
    key: "since",
    title: "Tính từ",
    render: (f) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnMinutes(f.windowStart)}
      </span>
    ),
  },
  {
    key: "returns",
    title: "Lần hoàn gần nhất",
    render: (f) => (
      <ul className="space-y-1 text-sm">
        {f.returns.map((r) => (
          <li key={r.id}>
            <span className="font-mono">{r.orderId}</span>
            {` · ${formatMoney(r.amount)} · ${formatVnMinutes(r.settledAt)}`}
          </li>
        ))}
      </ul>
    ),
  },
];

const ACTIONS: TableColumn<CodFlagRow> = {
  key: "actions",
  title: "Thao tác",
  render: (f) => <CodFlagRowControls flagId={f.id} />,
};

const DECISION: TableColumn<CodFlagRow> = {
  key: "decision",
  title: "Quyết định",
  render: (f) => (
    <span className="text-sm">
      {labelOf("sellerCodFlagOutcome", f.outcome)}
      <span className="block text-text-secondary">{f.note}</span>
    </span>
  ),
};

export function CodFlagsView({
  rows,
  nextCursor,
  status,
  canDecide,
  linkSeller,
  cursor = "",
  trail,
}: {
  rows: CodFlagRow[];
  nextCursor: string;
  status: CodFlagFilter;
  canDecide: boolean;
  linkSeller: boolean;
  cursor?: string;
  trail?: Trail;
}) {
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title="Cờ COD" />
      <FilterBar
        label="Lọc cảnh báo hoàn tiền COD"
        filters={COD_FLAG_FILTERS.map((f) => ({
          id: f.status,
          label: f.label,
        }))}
        current={status}
        hrefFor={(id) => codFlagsHref(id as CodFlagFilter)}
      />
      <Card>
        <Table<CodFlagRow>
          caption="Người bán có tỷ lệ hoàn tiền COD ngoài hệ thống bất thường"
          columns={[
            sellerColumn(linkSeller),
            ...COLUMNS,
            ...(status !== "OPEN" ? [DECISION] : canDecide ? [ACTIONS] : []),
          ]}
          dataSource={rows}
          rowKey="id"
          emptyText="Không có cảnh báo nào."
        />
      </Card>
      <Pagination
        pathname={"/admin/cod-flags"}
        params={{ status: status.toLowerCase(), cursor, ...trail }}
        nextCursor={nextCursor}
      />
    </div>
  );
}
