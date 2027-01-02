import type { SellerDispute, SellerDisputeRead } from "@/lib/gateway/disputes";
import { formatDateTime } from "@fe-platform/contract/date-time";
import { DisputeReason } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import {
  type StatusMeaning,
  StatusTag,
} from "@fe-platform/ui/adapters/StatusTag";
import React from "react";

const MEANINGS: Record<string, StatusMeaning> = {
  OPEN: "waiting",
  INVESTIGATING: "running",
  RESOLVED: "done",
  REJECTED: "refused",
};

export function SellerDisputes({
  read,
  retryHref,
}: {
  read: SellerDisputeRead;
  retryHref: string;
}) {
  if (read.status === "unavailable") {
    return (
      <Alert
        type="error"
        description="Chưa tải được khiếu nại."
        action={<a href={retryHref}>Thử lại</a>}
      />
    );
  }
  if (read.disputes.length === 0) return null;

  return (
    <section aria-label="Khiếu nại của người mua" className="space-y-3">
      {read.disputes.map((d) => (
        <DisputeRecord key={d.id} dispute={d} />
      ))}
    </section>
  );
}

export function DisputeRecord({ dispute: d }: { dispute: SellerDispute }) {
  return (
    <div
      data-testid="seller-dispute"
      className="space-y-1 rounded-xl border border-border-subtle bg-surface-card p-4 text-sm"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="font-medium">Khiếu nại của người mua</p>
        <StatusTag meaning={MEANINGS[d.status] ?? "stopped"}>
          {labelOf("disputeStatus", d.status)}
        </StatusTag>
      </div>
      {d.createdAt !== "" && <p>Mở lúc: {formatDateTime(d.createdAt)}</p>}
      {d.ruling !== "" && (
        <p>Phán quyết: {labelOf("disputeRuling", d.ruling)}</p>
      )}
      <p>
        Lý do của người mua:{" "}
        {labelOf("disputeReason", DisputeReason[d.reasonCode])}
      </p>
      {d.reason !== "" && (
        <p className="break-words text-text-secondary">{d.reason}</p>
      )}
    </div>
  );
}
