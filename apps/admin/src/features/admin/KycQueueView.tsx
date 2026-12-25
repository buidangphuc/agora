"use client";

import { useState } from "react";

import { formatVnSeconds } from "@/domain/dateTime";
import type { KycSubmissionView } from "@/lib/gateway/kyc";
import { KycRejectReason } from "@fe-platform/contract/platform/verification/v1/verification_pb";
import {
  kycDocumentTypeText,
  kycRejectReasonText,
} from "@fe-platform/contract/views/kyc";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { KycDocuments } from "./KycDocuments";
import { KycRowControls } from "./KycRowControls";
import type { KycStatus } from "./domain/casesParams";

const STATUS_LABELS: Record<KycStatus, string> = {
  PENDING: "Chờ duyệt",
  VERIFIED: "Đã xác minh",
  REJECTED: "Đã từ chối",
};

const FILTERS: { status: KycStatus; label: string }[] = [
  { status: "PENDING", label: "Đang chờ" },
  { status: "VERIFIED", label: "Đã được duyệt" },
  { status: "REJECTED", label: "Bị loại" },
];

function href(params: Record<string, string>) {
  return `/admin/cases?${new URLSearchParams(params).toString()}`;
}

const columns = (
  changed: Record<string, string>,
  onChanged: (id: string, error: string) => void,
): TableColumn<KycSubmissionView>[] => [
  {
    key: "id",
    title: "Mã hồ sơ",
    render: (it) => <span className="font-mono text-sm">{it.id}</span>,
  },
  {
    key: "user",
    title: "Người bán",
    render: (it) => (
      <span className="whitespace-nowrap font-mono text-sm text-text-secondary">
        {it.userId}
      </span>
    ),
  },
  {
    key: "doc",
    title: "Loại giấy tờ",
    render: (it) => kycDocumentTypeText(it.documentType),
  },
  {
    key: "created",
    title: "Gửi lúc",
    render: (it) => (
      <span className="whitespace-nowrap text-sm text-text-secondary">
        {formatVnSeconds(it.createdAt)}
      </span>
    ),
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (it) => (
      <span className="text-sm">
        {STATUS_LABELS[it.status]}
        {it.rejectReason !== KycRejectReason.UNSPECIFIED ? (
          <span className="block text-text-secondary">
            {kycRejectReasonText(it.rejectReason)}
          </span>
        ) : null}
      </span>
    ),
  },
  {
    key: "docs",
    title: "Tài liệu",
    render: (it) => (
      <KycDocuments
        item={it}
        changedError={changed[it.id]}
        onChanged={(error) => onChanged(it.id, error)}
      />
    ),
  },
  {
    key: "actions",
    title: "Thao tác",
    render: (it) =>
      it.status === "PENDING" ? (
        <KycRowControls
          item={it}
          documentChanged={it.id in changed}
          onChanged={(error) => onChanged(it.id, error)}
        />
      ) : null,
  },
];

export function KycQueueView({
  items,
  nextCursor,
  status,
}: {
  items: KycSubmissionView[];
  nextCursor: string;
  status: KycStatus;
}) {
  const [changed, setChanged] = useState<Record<string, string>>({});
  return (
    <div className="mt-6 space-y-4">
      <nav aria-label="Lọc hồ sơ xác minh" className="flex gap-3 text-sm">
        {FILTERS.map((f) => (
          <Link
            key={f.status}
            href={href({ tab: "kyc", status: f.status.toLowerCase() })}
            variant="secondary"
            size="sm"
            aria-current={f.status === status ? "true" : undefined}
          >
            {f.label}
          </Link>
        ))}
      </nav>
      <Card>
        {items.length === 0 ? (
          <p className="p-4 text-sm text-text-secondary">
            Không có hồ sơ nào đang chờ duyệt.
          </p>
        ) : (
          <Table<KycSubmissionView>
            caption="Hồ sơ xác minh người bán"
            columns={columns(changed, (id, error) =>
              setChanged((c) => ({ ...c, [id]: error })),
            )}
            dataSource={items}
            rowKey="id"
          />
        )}
      </Card>
      {nextCursor ? (
        <div className="flex justify-end">
          <Link
            href={href({
              tab: "kyc",
              status: status.toLowerCase(),
              cursor: nextCursor,
            })}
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
