"use client";

import type { Trail } from "@/domain/cursorTrail";
import { labelOf } from "@/domain/labels";
import { FilterBar } from "@fe-platform/ui/adapters/FilterBar";
import { Pagination } from "@fe-platform/ui/adapters/Pagination";
import { useState } from "react";

import { formatVnSeconds } from "@/domain/dateTime";
import type { KycSubmissionView } from "@/lib/gateway/kyc";
import { Card } from "@fe-platform/ui/adapters/Card";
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
  opened: Record<string, number[]>,
  onOpened: (id: string, index: number) => void,
): TableColumn<KycSubmissionView>[] => [
  {
    key: "id",
    title: "Mã hồ sơ",
    render: (it) => (
      <span className="inline-block min-w-24 break-all font-mono text-sm">
        {it.id}
      </span>
    ),
  },
  {
    key: "user",
    title: "Người bán",
    render: (it) => (
      <span className="inline-block min-w-24 break-all font-mono text-sm text-text-secondary">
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
    key: "docs",
    title: "Tài liệu",
    render: (it) =>
      canOpen ? (
        <KycDocuments
          item={it}
          changedError={changed[it.id]}
          onChanged={(error) => onChanged(it.id, error)}
          onOpened={(index) => onOpened(it.id, index)}
        />
      ) : (
        <KycDocumentCount item={it} changedError={changed[it.id]} />
      ),
  },
  {
    key: "created",
    title: "Gửi lúc",
    render: (it) => (
      <span className="text-sm text-text-secondary">
        {formatVnSeconds(it.createdAt)}
      </span>
    ),
  },
  {
    key: "status",
    title: "Trạng thái",
    render: (it) => <KycStatusText item={it} />,
  },
  ...(canDecide ? [actions(changed, onChanged, opened, canOpen)] : []),
];

const actions = (
  changed: Record<string, string>,
  onChanged: (id: string, error: string) => void,
  opened: Record<string, number[]>,
  canOpen: boolean,
): TableColumn<KycSubmissionView> => ({
  key: "actions",
  title: "Thao tác",
  render: (it) =>
    it.status === "PENDING" ? (
      <KycRowControls
        item={it}
        documentChanged={it.id in changed}
        allOpened={!canOpen || (opened[it.id]?.length ?? 0) >= it.documentCount}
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
  cursor = "",
  trail,
}: {
  items: KycSubmissionView[];
  nextCursor: string;
  status: KycStatus;
  canOpen: boolean;
  canDecide: boolean;
  cursor?: string;
  trail?: Trail;
}) {
  const [changed, setChanged] = useState<Record<string, string>>({});
  const [opened, setOpened] = useState<Record<string, number[]>>({});
  return (
    <div className="space-y-4">
      <PageHeader app="work" title="Hồ sơ xác minh" />
      <FilterBar
        label="Lọc hồ sơ xác minh"
        filters={FILTERS.map((f) => ({
          id: f.status,
          label: f.label,
        }))}
        current={status}
        hrefFor={(id) => kycHref(id as KycStatus)}
      />
      <Card>
        {items.length === 0 ? (
          <p className="p-4 text-sm text-text-secondary">
            Không có hồ sơ nào đang chờ duyệt.
          </p>
        ) : (
          <Table<KycSubmissionView>
            caption="Hồ sơ xác minh người bán"
            columns={columns(
              { canOpen, canDecide },
              changed,
              (id, error) => setChanged((c) => ({ ...c, [id]: error })),
              opened,
              (id, index) =>
                setOpened((o) => ({
                  ...o,
                  [id]: [...new Set([...(o[id] ?? []), index])],
                })),
            )}
            dataSource={items}
            rowKey="id"
          />
        )}
      </Card>
      <Pagination
        pathname={"/admin/kyc"}
        params={{ status: status.toLowerCase(), cursor, ...trail }}
        nextCursor={nextCursor}
      />
    </div>
  );
}
