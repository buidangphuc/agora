import type { Trail } from "@/domain/cursorTrail";
import type { UndoQueue } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";
import { Tabs } from "@fe-platform/ui/adapters/Tabs";
import { Tag } from "@fe-platform/ui/adapters/Tag";

import { formatDateTime } from "@/domain/dateTime";
import { OrderRef } from "@/features/orders/OrderRef";
import type { UndoQueueCountRow, UndoWorkRow } from "@/lib/gateway/undos";

import { AmountCell } from "./AmountCell";
import { ClaimCell } from "./ClaimCell";
import { ReadFailure } from "./ReadFailure";
import { ReasonCell } from "./ReasonCell";
import { UndoControls, type UndoRights, offeredActions } from "./UndoControls";
import { UndoStatus } from "./UndoStatus";
import {
  UNDOS_PATH,
  ageText,
  disputeHref,
  isDisputeQueue,
  isTransferQueue,
  queueHref,
  queueName,
  queueOf,
  queueTab,
  tabId,
} from "./domain/queues";

const EMPTY = "Không có việc nào đang chờ.";
const EMPTY_LIST = "Không có việc nào trong danh sách này.";

export function UndoWorkView({
  counts,
  queue,
  items,
  cursor,
  nextCursor,
  canDecide,
  canRetry,
  canCloseHold,
  linkOrder,
  error,
  trail,
}: UndoRights & {
  counts: UndoQueueCountRow[];
  queue: UndoQueue;
  items: UndoWorkRow[];
  cursor: string;
  nextCursor: string;
  linkOrder: boolean;
  error?: "unavailable";
  trail?: Trail;
}) {
  const now = Date.now();
  const idle =
    !error && items.length === 0 && counts.every((c) => c.count === 0);
  const columns: TableColumn<UndoWorkRow>[] = [
    {
      key: "order",
      title: "Đơn hàng",
      render: ({ undo }) => <OrderRef id={undo.orderId} link={linkOrder} />,
    },
    {
      key: "kind",
      title: "Yêu cầu",
      render: ({ undo }) => <ClaimCell undo={undo} />,
    },
    {
      key: "status",
      title: "Tình trạng",
      render: ({ undo }) => <UndoStatus undo={undo} />,
    },
    {
      key: "reason",
      title: "Lý do",
      render: ({ undo }) => <ReasonCell undo={undo} />,
    },
    {
      key: "amount",
      title: "Hoàn",
      align: "right",
      render: ({ undo }) => <AmountCell undo={undo} />,
    },
    {
      key: "since",
      title: "Chờ từ",
      render: ({ since, late }) => (
        <span className="flex flex-col items-start gap-1">
          <span>{since ? formatDateTime(since) : ""}</span>
          <span>{since ? ageText(since, now) : ""}</span>
          {late ? <Tag color="warning">Quá hạn</Tag> : null}
        </span>
      ),
    },
    {
      key: "actions",
      title: "Thao tác",
      render: ({ undo }) => (
        <div className="flex flex-col items-start gap-2">
          {isTransferQueue(queue) ? (
            <Link
              href={`/admin/payouts/refunds?order=${encodeURIComponent(undo.orderId)}`}
              variant="secondary"
              size="sm"
            >
              Xem khoản chuyển
            </Link>
          ) : null}
          {isDisputeQueue(queue) &&
          undo.disputeId &&
          !undo.disputeUnconfirmed ? (
            <Link
              href={disputeHref(undo.disputeId)}
              variant="secondary"
              size="sm"
            >
              Xem khiếu nại
            </Link>
          ) : null}
          <UndoControls
            undo={undo}
            actions={offeredActions(undo, {
              canDecide,
              canRetry,
              canCloseHold,
            })}
          />
        </div>
      ),
    },
  ];
  return (
    <div className="mx-auto max-w-6xl space-y-4 p-6">
      <PageHeader app="work" title="Việc cần xử lý" />
      {counts.length > 0 ? (
        <Tabs
          label="Hàng chờ"
          activeId={tabId(queue)}
          hrefFor={(id) => queueHref(queueOf(id))}
          items={counts.map((c) => queueTab(c, now))}
        />
      ) : null}
      {error ? (
        <Card padded>
          <ReadFailure text="Chưa tải được danh sách này. Vui lòng thử lại sau." />
        </Card>
      ) : idle ? (
        <p className="text-sm text-text-secondary">{EMPTY}</p>
      ) : (
        <Card>
          <Table<UndoWorkRow>
            caption="Việc cần xử lý"
            columns={columns}
            dataSource={items}
            rowKey={(r) => r.undo.key}
            emptyText={EMPTY_LIST}
          />
        </Card>
      )}
      <Pagination
        pathname={UNDOS_PATH}
        params={{
          queue: queueName(queue),
          cursor,
          ...trail,
        }}
        nextCursor={nextCursor}
      />
    </div>
  );
}
