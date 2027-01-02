"use client";

import { useState } from "react";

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
  const [cancelling, setCancelling] = useState(false);
  const [handing, setHanding] = useState(false);

  return (
    <div className="space-y-3">
      {message ? <Alert type="success" description={message} /> : null}
      <div className="flex flex-wrap gap-3">
        {canShip ? (
          <Button
            type="button"
            onClick={() => {
              setMessage("");
              setHanding(true);
            }}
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
        isOpen={handing}
        onClose={() => setHanding(false)}
        title="Bàn giao vận chuyển"
        consequence="Đơn chuyển sang đang giao và người mua được báo."
        facts={[{ label: "Mã đơn", value: orderId }]}
        confirmText="Xác nhận bàn giao"
        onConfirm={async () => {
          const result = await handOverOrderAction(orderId);
          if (result.ok) setMessage(result.data.message);
          return result;
        }}
      />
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
