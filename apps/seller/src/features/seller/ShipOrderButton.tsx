"use client";

import { updateOrderStatusAction } from "@/features/order/actions";
import { OrderStatus } from "@fe-platform/contract/platform/order/v1/order_pb";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button, type ButtonVariant } from "@fe-platform/ui/adapters/Button";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

/**
 * "Xác nhận gửi" / "Bàn giao vận chuyển": moves one order to SHIPPED through
 * updateOrderStatusAction. It is pending and disabled on its own row only.
 * With `withConfirm` (order detail) a confirm Modal asks first and takes an
 * optional carrier tracking number; no tracking number is ever invented.
 */
export function ShipOrderButton({
  orderId,
  label = "Xác nhận gửi",
  variant = "outline",
  size = "sm",
  withConfirm = false,
}: {
  orderId: string;
  label?: string;
  variant?: ButtonVariant;
  size?: "xs" | "sm" | "md";
  withConfirm?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [tracking, setTracking] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  async function ship() {
    setError("");
    const ran = await run(() =>
      updateOrderStatusAction(
        orderId,
        OrderStatus.SHIPPED,
        tracking.trim() || undefined,
      ),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setOpen(false);
      toast.success("Đã bàn giao vận chuyển");
    } else {
      setError(res.error);
      toast.error(res.error);
    }
  }

  function close() {
    if (pending) return;
    setOpen(false);
    setError("");
  }

  return (
    <>
      <Button
        size={size}
        variant={variant}
        isLoading={pending && !withConfirm}
        onClick={() => (withConfirm ? setOpen(true) : ship())}
      >
        {label}
      </Button>
      {withConfirm && (
        <Modal
          isOpen={open}
          onClose={close}
          size="sm"
          title="Bàn giao cho đơn vị vận chuyển?"
          description="Đơn hàng sẽ chuyển sang trạng thái Đang giao hàng."
          footer={
            <>
              <Button variant="outline" onClick={close} disabled={pending}>
                Huỷ
              </Button>
              <Button onClick={ship} isLoading={pending}>
                Xác nhận bàn giao
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            <Input
              label="Mã vận đơn (nếu có)"
              value={tracking}
              onChange={(e) => setTracking(e.target.value)}
              disabled={pending}
            />
            {error && <Alert type="error" description={error} />}
          </div>
        </Modal>
      )}
    </>
  );
}
