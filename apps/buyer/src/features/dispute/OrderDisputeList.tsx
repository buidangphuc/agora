import React from "react";

import type { ViewDispute } from "@/lib/gateway/disputes";
import { DisputeItem } from "./DisputeItem";

export function OrderDisputeList({
  disputes,
  failed = false,
}: {
  disputes: ViewDispute[];
  failed?: boolean;
}) {
  if (!failed && disputes.length === 0) return null;

  return (
    <section aria-label="Khiếu nại" className="space-y-3">
      <h3 className="text-sm font-bold text-text-primary">Khiếu nại</h3>
      {failed ? (
        <p className="text-sm text-text-secondary">
          Không tải được danh sách khiếu nại.
        </p>
      ) : (
        <ul className="space-y-3">
          {disputes.map((d) => (
            <li key={d.id}>
              <DisputeItem dispute={d} />
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
