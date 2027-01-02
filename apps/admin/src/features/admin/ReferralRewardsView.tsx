import { formatVnMinutes } from "@/domain/dateTime";
import { labelOf } from "@/domain/labels";
import type {
  HeldRewardRow,
  HeldRewardStatus,
} from "@/lib/gateway/referralRewards";
import { formatMoney } from "@fe-platform/ui";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { ReferralRewardControls } from "./ReferralRewardControls";
import { REWARD_FILTERS, rewardsHref } from "./domain/referralRewardParams";

const xu = new Intl.NumberFormat("vi-VN");

function UserLink({ id, link }: { id: string; link: boolean }) {
  if (!link) return <span className="font-mono text-sm">{id}</span>;
  return (
    <Link
      href={`/admin/users?query=${encodeURIComponent(id)}`}
      variant="subtle"
      size="sm"
    >
      {id}
    </Link>
  );
}

function Decision({ reward }: { reward: HeldRewardRow }) {
  if (!reward.resolution) return <span>Đơn bị trả hàng</span>;
  return (
    <div className="space-y-1 text-sm">
      <p>{reward.note}</p>
      <p className="text-text-secondary">
        {reward.resolvedBy || "Tài khoản đã xóa"},{" "}
        {formatVnMinutes(reward.resolvedAt)}
      </p>
    </div>
  );
}

const userColumns = (link: boolean): TableColumn<HeldRewardRow>[] => [
  {
    key: "referrer",
    title: "Người mời",
    render: (r) => <UserLink id={r.referrerId} link={link} />,
  },
  {
    key: "referee",
    title: "Người được mời",
    render: (r) => <UserLink id={r.refereeId} link={link} />,
  },
];

const COLUMNS: TableColumn<HeldRewardRow>[] = [
  { key: "order", title: "Đơn hàng", dataIndex: "orderId" },
  { key: "shop", title: "Shop", dataIndex: "sellerId" },
  {
    key: "total",
    title: "Tiền đã trả",
    align: "right",
    render: (r) => (
      <span className="whitespace-nowrap tabular-nums">
        {formatMoney(r.orderTotal)}
      </span>
    ),
  },
  {
    key: "amount",
    title: "Thưởng",
    align: "right",
    render: (r) => (
      <span className="whitespace-nowrap font-semibold tabular-nums">
        {`${xu.format(r.amountXu)} xu`}
      </span>
    ),
  },
  {
    key: "signals",
    title: "Dấu hiệu",
    render: (r) => (
      <ul className="list-disc space-y-1 pl-4 text-sm">
        {r.signals.map((s) => (
          <li key={s}>{labelOf("referralHoldSignal", s)}</li>
        ))}
      </ul>
    ),
  },
  {
    key: "created",
    title: "Ngày tạo",
    render: (r) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnMinutes(r.createdAt)}
      </span>
    ),
  },
];

const columnsFor = (
  status: HeldRewardStatus,
  linkUsers: boolean,
  canDecide: boolean,
): TableColumn<HeldRewardRow>[] => {
  const columns = [...userColumns(linkUsers), ...COLUMNS];
  if (status !== "HELD") {
    columns.push({
      key: "decision",
      title: "Quyết định",
      render: (r) => <Decision reward={r} />,
    });
  } else if (canDecide) {
    columns.push({
      key: "actions",
      title: "Thao tác",
      render: (r) => <ReferralRewardControls rewardId={r.id} />,
    });
  }
  return columns;
};

export function ReferralRewardsView({
  rows,
  nextCursor,
  status,
  linkUsers,
  canDecide,
}: {
  rows: HeldRewardRow[];
  nextCursor: string;
  status: HeldRewardStatus;
  linkUsers: boolean;
  canDecide: boolean;
}) {
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title="Thưởng giới thiệu" />
      <nav aria-label="Lọc thưởng giới thiệu" className="flex gap-3 text-sm">
        {REWARD_FILTERS.map((f) => (
          <Link
            key={f.status}
            href={rewardsHref(f.status)}
            variant="secondary"
            size="sm"
            aria-current={f.status === status ? "true" : undefined}
          >
            {f.label}
          </Link>
        ))}
      </nav>
      <Card>
        <Table<HeldRewardRow>
          caption="Thưởng giới thiệu cần xem xét"
          columns={columnsFor(status, linkUsers, canDecide)}
          dataSource={rows}
          rowKey="id"
          emptyText="Không có thưởng nào."
        />
      </Card>
      {nextCursor ? (
        <div className="flex justify-end">
          <Link
            href={rewardsHref(status, nextCursor)}
            variant="secondary"
            size="sm"
            fullWidth="mobile"
          >
            Trang sau
          </Link>
        </div>
      ) : null}
    </div>
  );
}
