import { labelOf } from "@fe-platform/contract/views/labels";
import {
  StatusTag,
  type StatusMeaning,
} from "@fe-platform/ui/adapters/StatusTag";
import React from "react";

import type { ViewDispute } from "@/lib/gateway/disputes";

const meanings: Record<ViewDispute["status"], StatusMeaning> = {
  OPEN: "waiting",
  INVESTIGATING: "running",
  RESOLVED: "done",
  REJECTED: "refused",
  UNKNOWN: "stopped",
};

export function DisputeItem({ dispute }: { dispute: ViewDispute }) {
  return (
    <div
      data-testid="dispute-item"
      className="space-y-1 rounded-lg border border-border-subtle bg-surface-muted p-3 text-sm"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="font-medium text-text-primary">Khiếu nại của bạn</p>
        <StatusTag meaning={meanings[dispute.status]}>
          {labelOf("disputeStatus", dispute.status)}
        </StatusTag>
      </div>
      {dispute.ruling !== "" && (
        <p className="text-text-primary">
          {labelOf("disputeRulingBuyer", dispute.ruling)}
        </p>
      )}
      {dispute.resolution !== "" && (
        <p className="break-words text-text-secondary">{dispute.resolution}</p>
      )}
      <p className="break-words text-text-secondary">{dispute.reason}</p>
    </div>
  );
}
