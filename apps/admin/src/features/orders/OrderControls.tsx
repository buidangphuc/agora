"use client";

import { useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";

import { forceCancelAction, handOverOrderAction } from "./actions";

export function OrderControls({
  orderId,
  canShip,
  canCancel,
  shipped,
}: {
  orderId: string;
  canShip: boolean;
  canCancel: boolean;
  shipped: boolean;
}) {
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [cancelling, setCancelling] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();

  async function send(action: () => ReturnType<typeof handOverOrderAction>) {
    if (pending) return;
    setError("");
    setMessage("");
    const ran = await run(action);
    if (!ran.ok) return;
    if (ran.value.ok) setMessage(ran.value.data.message);
    else setError(ran.value.error);
  }

  return (
    <div className="space-y-3">
      {message ? <Alert type="success" description={message} /> : null}
      {error ? <Alert type="error" description={error} /> : null}
      <div className="flex flex-wrap gap-3">
        {canShip ? (
          <Button
            type="button"
            isLoading={pending}
            disabled={pending}
            onClick={() => send(() => handOverOrderAction(orderId))}
          >
            Bàn giao vận chuyển
          </Button>
        ) : null}
        {canCancel ? (
          <Button
            type="button"
            variant="danger"
            onClick={() => setCancelling(true)}
          >
            Buộc hủy đơn
          </Button>
        ) : null}
      </div>
      <ConfirmDialog
        isOpen={cancelling}
        onClose={() => setCancelling(false)}
        title="Buộc hủy đơn"
        consequence={
          shipped
            ? "Chỉ hủy khi đơn không có kiện, hoặc kiện đã hoàn về shop hoặc đã hủy. Kiện thất lạc, hư hỏng hoặc đã giao: không hủy tại đây, hãy báo kỹ thuật. Đơn sẽ bị hủy và không thể hoàn tác."
            : "Đơn sẽ bị hủy và tồn kho được hoàn trả. Không thể hoàn tác."
        }
        facts={[{ label: "Mã đơn", value: orderId }]}
        confirmText="Xác nhận hủy đơn"
        tone="danger"
        onConfirm={async () => {
          const result = await forceCancelAction(orderId);
          if (result.ok) setMessage(result.data.message);
          return result;
        }}
      />
    </div>
  );
}
