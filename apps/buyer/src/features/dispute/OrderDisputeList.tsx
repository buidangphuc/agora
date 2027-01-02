import React from "react";

import { ReadFailure } from "@/components/ReadFailure";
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
        <ReadFailure message="Không tải được danh sách khiếu nại." />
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
