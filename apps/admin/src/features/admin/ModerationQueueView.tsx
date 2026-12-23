"use client";

import { useState } from "react";

import { formatVnSeconds } from "@/domain/dateTime";
import type { ReviewItemView } from "@/lib/gateway/eval";

import { formatPrice } from "@/components/ui/format";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { ModerationRowControls } from "./ModerationRowControls";
import { ReviewItemControls } from "./ReviewItemControls";

export interface QueueItem {
  id: string;
  title: string;
  sellerId: string;
  price: number;
  submittedAt: string;
  screenFlags: string[];
}

type Row =
  | { kind: "listing"; id: string; item: QueueItem }
  | { kind: "review"; id: string; item: ReviewItemView };

function nextHref(
  basePath: string,
  tab: string | undefined,
  cursor: string,
  reviewToken: string,
) {
  const q = new URLSearchParams();
  if (tab) q.set("tab", tab);
  if (cursor) q.set("cursor", cursor);
  if (reviewToken) q.set("rt", reviewToken);
  return `${basePath}?${q.toString()}`;
}

function ReviewTitle({ item }: { item: ReviewItemView }) {
  return (
    <div className="block min-w-40 max-w-xs space-y-1 break-words">
      <span className="block font-semibold">Trả lời trợ lý</span>
      <span className="block text-sm">{item.answer}</span>
      {item.cards.map((c) => (
        <span
          key={`${c.title}|${c.imageUrl}`}
          className="flex items-center gap-2 text-sm"
        >
          <img src={c.imageUrl} alt={c.title} className="h-10 w-10 rounded" />
          <span>{c.title}</span>
          <span className="whitespace-nowrap">{formatPrice(c.price)}</span>
        </span>
      ))}
    </div>
  );
}

const COLUMNS: TableColumn<Row>[] = [
  {
    key: "title",
    title: "Tin đăng",
    render: (r) =>
      r.kind === "review" ? (
        <ReviewTitle item={r.item} />
      ) : (
        <span className="block min-w-40 max-w-xs break-words font-semibold">
          {r.item.title}
        </span>
      ),
  },
  {
    key: "seller",
    title: "Người bán",
    render: (r) => (
      <span className="whitespace-nowrap font-mono text-sm text-text-secondary">
        {r.kind === "listing" ? r.item.sellerId : ""}
      </span>
    ),
  },
  {
    key: "price",
    title: "Giá",
    align: "right",
    render: (r) => (
      <span className="whitespace-nowrap font-semibold">
        {r.kind === "listing" ? formatPrice(r.item.price) : ""}
      </span>
    ),
  },
  {
    key: "submitted",
    title: "Gửi lúc",
    render: (r) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnSeconds(
          r.kind === "listing" ? r.item.submittedAt : r.item.createdAt,
        )}
      </span>
    ),
  },
  {
    key: "flags",
    title: "Cờ kiểm tra",
    render: (r) => (
      <span className="block min-w-32 break-words text-sm">
        {r.kind === "listing" ? r.item.screenFlags.join(", ") : ""}
      </span>
    ),
  },
];

export function ModerationQueueView({
  items,
  nextCursor,
  basePath,
  tab,
  reviewItems = [],
  reviewNextToken = "",
}: {
  items: QueueItem[];
  nextCursor: string;
  basePath: string;
  tab?: string;
  reviewItems?: ReviewItemView[];
  reviewNextToken?: string;
}) {
  const [resolved, setResolved] = useState<string[]>([]);
  const rows: Row[] = [
    ...items.map((item): Row => ({ kind: "listing", id: item.id, item })),
    ...reviewItems
      .filter((r) => !resolved.includes(r.itemId))
      .map(
        (item): Row => ({
          kind: "review",
          id: `review:${item.itemId}`,
          item,
        }),
      ),
  ];
  const columns: TableColumn<Row>[] = [
    ...COLUMNS,
    {
      key: "actions",
      title: "Thao tác",
      render: (r) =>
        r.kind === "listing" ? (
          <ModerationRowControls item={r.item} />
        ) : (
          <ReviewItemControls
            item={r.item}
            onResolved={(id) => setResolved((prev) => [...prev, id])}
          />
        ),
    },
  ];
  return (
    <div className="mt-6 space-y-4">
      <Card>
        {rows.length === 0 ? (
          <Empty description="Hàng chờ trống" />
        ) : (
          <Table<Row>
            caption="Hàng chờ kiểm duyệt"
            columns={columns}
            dataSource={rows}
            rowKey="id"
          />
        )}
      </Card>
      {nextCursor || reviewNextToken ? (
        <div className="flex justify-end">
          <Link
            href={nextHref(basePath, tab, nextCursor, reviewNextToken)}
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
