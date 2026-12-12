"use client";

import { useState } from "react";

import type { ReviewItemView } from "@/lib/gateway/eval";

import { Button } from "@/components/ui/Button";
import { Card } from "@/components/ui/Card";
import { Empty } from "@/components/ui/Empty";
import { Link } from "@/components/ui/Link";
import { Table, type TableColumn } from "@/components/ui/Table";
import { useToast } from "@/components/ui/ToastProvider";
import { formatPrice } from "@/components/ui/format";
import { usePending } from "@/lib/usePending";

import { ModerateDialog } from "./ModerateDialog";
import { formatVnSeconds } from "./casesParams";
import { moderateListingAction } from "./moderationActions";
import { resolveReviewItemAction } from "./reviewItemActions";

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

function QueueActions({ item }: { item: QueueItem }) {
  const [dialog, setDialog] = useState<"reject" | "ban" | null>(null);
  const { pending, run } = usePending();
  const toast = useToast();

  async function approve() {
    if (pending) return;
    const res = await run(() =>
      moderateListingAction(item.id, "approve", "", ""),
    );
    if (res.ok) toast.success(res.message);
    else toast.error(res.error);
  }

  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={approve} disabled={pending}>
          Duyệt
        </Button>
        <Button size="sm" variant="outline" onClick={() => setDialog("reject")}>
          Từ chối
        </Button>
        <Button size="sm" variant="danger" onClick={() => setDialog("ban")}>
          Khóa
        </Button>
      </div>
      <ModerateDialog
        listingId={item.id}
        decision={dialog ?? undefined}
        isOpen={dialog !== null}
        onClose={() => setDialog(null)}
      />
    </>
  );
}

function ReviewActions({
  item,
  onResolved,
}: {
  item: ReviewItemView;
  onResolved: (id: string) => void;
}) {
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  const { pending, run } = usePending();
  const toast = useToast();

  async function resolve(verdict: "pass" | "fail") {
    if (pending) return;
    if (verdict === "fail" && !reason.trim()) {
      setError("Cần nhập lý do");
      return;
    }
    setError("");
    const res = await run(() =>
      resolveReviewItemAction(
        item.itemId,
        verdict,
        verdict === "fail" ? reason : "",
      ),
    );
    if (res.ok) {
      toast.success(res.message);
      onResolved(item.itemId);
    } else if (verdict === "fail") {
      setError(res.error);
    } else {
      toast.error(res.error);
    }
  }

  return (
    <div className="space-y-2">
      <div className="flex gap-2">
        <Button size="sm" onClick={() => resolve("pass")} disabled={pending}>
          Duyệt
        </Button>
        <Button
          size="sm"
          variant="outline"
          onClick={() => setRejecting(true)}
          disabled={pending}
        >
          Từ chối
        </Button>
      </div>
      {rejecting ? (
        <div className="space-y-2">
          <label className="block text-sm" htmlFor={`reason-${item.itemId}`}>
            Lý do
          </label>
          <textarea
            id={`reason-${item.itemId}`}
            className="w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
          {error ? (
            <p role="alert" className="text-sm text-text-secondary">
              {error}
            </p>
          ) : null}
          <Button
            size="sm"
            variant="danger"
            onClick={() => resolve("fail")}
            disabled={pending}
          >
            Xác nhận
          </Button>
        </div>
      ) : null}
    </div>
  );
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
          <QueueActions item={r.item} />
        ) : (
          <ReviewActions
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
