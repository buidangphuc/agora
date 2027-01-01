import type { PaymentMethod } from "@fe-platform/contract/platform/payment/v1/payment_pb";
import { Card } from "@fe-platform/ui/adapters/Card";
import { UndoCard } from "@fe-platform/ui/adapters/UndoCard";

import type { UndoList } from "@/lib/gateway/undos";

import { ReadFailure } from "./ReadFailure";
import { UndoControls, type UndoRights, offeredActions } from "./UndoControls";

export function OrderUndoSection({
  list,
  method,
  canDecide,
  canRetry,
  canCloseHold,
}: UndoRights & { list: UndoList; method: PaymentMethod }) {
  if (list.status !== "ok") {
    return <ReadFailure text="Chưa tải được phần hoàn và trả." />;
  }
  if (list.undos.length === 0) {
    return (
      <p className="text-sm text-text-secondary">
        Chưa có yêu cầu trả hàng hay hoàn tiền
      </p>
    );
  }
  return (
    <div className="space-y-3">
      {list.undos.map((undo) => {
        const actions = offeredActions(undo, {
          canDecide,
          canRetry,
          canCloseHold,
        });
        return (
          <Card key={undo.key}>
            <UndoCard undo={undo} reader="staff" method={method}>
              {actions.length > 0 ? (
                <UndoControls undo={undo} actions={actions} />
              ) : null}
            </UndoCard>
          </Card>
        );
      })}
    </div>
  );
}
