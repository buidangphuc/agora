"use client";

import { labelOf } from "@/domain/labels";
import { useState } from "react";

import { formatVnSeconds } from "@/domain/dateTime";
import type { KycSubmissionView } from "@/lib/gateway/kyc";
import { Card } from "@fe-platform/ui/adapters/Card";
import { Link } from "@fe-platform/ui/adapters/Link";
import { PageHeader } from "@fe-platform/ui/adapters/PageHeader";
import { Table, type TableColumn } from "@fe-platform/ui/adapters/Table";

import { KycDocumentCount, KycDocuments } from "./KycDocuments";
import { KycDocumentTypeText, KycStatusText } from "./KycLabels";
import { KycRowControls } from "./KycRowControls";
import { type KycStatus, kycHref } from "./domain/kycParams";

const FILTERS: { status: KycStatus; label: string }[] = (
  ["PENDING", "VERIFIED", "REJECTED"] as const
).map((status) => ({ status, label: labelOf("verificationStatus", status) }));

const columns = (
  { canOpen, canDecide }: { canOpen: boolean; canDecide: boolean },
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
    render: (it) => <KycDocumentTypeText type={it.documentType} />,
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
    render: (it) => <KycStatusText item={it} />,
  },
  {
    key: "docs",
    title: "Tài liệu",
    render: (it) =>
      canOpen ? (
        <KycDocuments
          item={it}
          changedError={changed[it.id]}
          onChanged={(error) => onChanged(it.id, error)}
        />
      ) : (
        <KycDocumentCount item={it} changedError={changed[it.id]} />
      ),
  },
  ...(canDecide ? [actions(changed, onChanged)] : []),
];

const actions = (
  changed: Record<string, string>,
  onChanged: (id: string, error: string) => void,
): TableColumn<KycSubmissionView> => ({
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
});

export function KycQueueView({
  items,
  nextCursor,
  status,
  canOpen,
  canDecide,
}: {
  items: KycSubmissionView[];
  nextCursor: string;
  status: KycStatus;
  canOpen: boolean;
  canDecide: boolean;
}) {
  const [changed, setChanged] = useState<Record<string, string>>({});
  return (
    <div className="mt-6 space-y-4">
      <PageHeader app="work" title="Hồ sơ xác minh" />
      <nav aria-label="Lọc hồ sơ xác minh" className="flex gap-3 text-sm">
        {FILTERS.map((f) => (
          <Link
            key={f.status}
            href={kycHref(f.status)}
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
            columns={columns({ canOpen, canDecide }, changed, (id, error) =>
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
            href={kycHref(status, nextCursor)}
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
