"use client";

import type { Trail } from "@/domain/cursorTrail";
import { type ViewScreenFlag, screenFlagText } from "@/domain/labels";
import { ReadFailure } from "@/features/undos/ReadFailure";
import { formatMoney } from "@fe-platform/ui";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { useState } from "react";
import { joinQueueCursor } from "./domain/queueCursor";

import { formatVnSeconds } from "@/domain/dateTime";
import type { ReviewItemView } from "@/lib/gateway/eval";

import { Card } from "@fe-platform/ui/adapters/Card";
import { Empty } from "@fe-platform/ui/adapters/Empty";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { ListingPictures } from "./ListingPictures";
import { ModerationRowControls } from "./ModerationRowControls";
import { ReviewItemControls } from "./ReviewItemControls";

export interface QueueItem {
  id: string;
  title: string;
  description?: string;
  imageUrls?: string[];
  sellerId: string;
  price: number;
  submittedAt: string;
  screenFlags: ViewScreenFlag[];
}

type Row =
  | { kind: "listing"; id: string; item: QueueItem }
  | { kind: "review"; id: string; item: ReviewItemView };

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
          <span className="whitespace-nowrap">{formatMoney(c.price)}</span>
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
        <span className="block min-w-40 max-w-sm space-y-2 break-words">
          <Link href={`/admin/listings/${encodeURIComponent(r.item.id)}`}>
            {r.item.title}
          </Link>
          <ListingPictures title={r.item.title} urls={r.item.imageUrls ?? []} />
          <span className="line-clamp-4 block whitespace-pre-wrap text-sm">
            {r.item.description}
          </span>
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
        {r.kind === "listing" ? formatMoney(r.item.price) : ""}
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
        {r.kind === "listing"
          ? r.item.screenFlags.map((f) => screenFlagText(f)).join(", ")
          : ""}
      </span>
    ),
  },
];

export function ModerationQueueView({
  items,
  nextCursor,
  basePath,
  canDecide,
  reviewItems = [],
  reviewNextToken = "",
  reviewsFailed = false,
  cursor = "",
  trail,
}: {
  items: QueueItem[];
  nextCursor: string;
  basePath: string;
  canDecide: boolean;
  reviewItems?: ReviewItemView[];
  reviewNextToken?: string;
  reviewsFailed?: boolean;
  cursor?: string;
  trail?: Trail;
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
  const actions: TableColumn<Row> = {
    key: "actions",
    title: "Thao tác",
    render: (r) =>
      r.kind === "review" ? (
        <ReviewItemControls
          item={r.item}
          onResolved={(id) => setResolved((prev) => [...prev, id])}
        />
      ) : canDecide ? (
        <ModerationRowControls item={r.item} />
      ) : null,
  };
  const columns =
    canDecide || reviewItems.length > 0 ? [...COLUMNS, actions] : COLUMNS;
  return (
    <div className="mt-6 space-y-4">
      {reviewsFailed ? (
        <Card padded>
          <ReadFailure text="Chưa tải được câu trả lời của trợ lý. Vui lòng thử lại sau." />
        </Card>
      ) : null}
      {reviewsFailed && rows.length === 0 ? null : (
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
      )}
      <Pagination
        pathname={basePath}
        params={{ cursor, ...trail }}
        nextCursor={joinQueueCursor(nextCursor, reviewNextToken)}
      />
    </div>
  );
}
