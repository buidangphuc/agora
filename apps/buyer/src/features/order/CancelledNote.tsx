import { UndoKind } from "@fe-platform/contract/platform/order/v1/order_pb";
import { undoFacts, undoSentence } from "@fe-platform/contract/views/undos";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import React from "react";

import type { ViewOrder } from "@/lib/gateway/orders";
import type { ViewUndo } from "@/lib/gateway/undos";

export function CancelledNote({
  order,
  note,
  undos,
}: {
  order: ViewOrder;
  note: string;
  undos: ViewUndo[];
}) {
  const cancel = undos.find((u) => u.kind === UndoKind.CANCEL);
  return (
    <Alert
      type="warning"
      title="Đơn hàng đã hủy"
      description={
        <span className="flex flex-col gap-1">
          <span>{note}</span>
          {cancel && (
            <>
              <span>{undoSentence(cancel, "buyer", order.paymentMethod)}</span>
              {undoFacts(cancel, "buyer").map((fact) => (
                <span key={fact}>{fact}</span>
              ))}
              <a
                href={`/account/orders/${order.id}?tab=returns`}
                className="font-medium underline"
              >
                Xem phần hoàn và trả
              </a>
            </>
          )}
        </span>
      }
    />
  );
}
