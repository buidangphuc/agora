import { labelOf } from "@fe-platform/contract/views/labels";
import { ExpiringLink } from "@fe-platform/ui/adapters/ExpiringLink";
import {
  type StatusMeaning,
  StatusTag,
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
      {dispute.reasonCode ? (
        <p className="text-text-secondary">
          {`Lý do: ${labelOf("disputeReason", dispute.reasonCode)}`}
        </p>
      ) : null}
      <p className="break-words text-text-secondary">{dispute.reason}</p>
      {dispute.evidenceLinks && dispute.evidenceLinks.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {dispute.evidenceLinks.map((link, index) => (
            <li key={link}>
              <ExpiringLink
                href={link}
                className="block h-14 w-14 rounded-lg focus-visible:ring-2 focus-visible:ring-focus-ring"
              >
                <img
                  src={link}
                  alt={`Ảnh bằng chứng ${index + 1}`}
                  className="h-14 w-14 rounded-lg object-cover"
                />
              </ExpiringLink>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
