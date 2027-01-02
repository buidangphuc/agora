"use client";

import { unstable_rethrow } from "next/navigation";

import { shipOrderAction } from "@/features/order/actions";
import { NO_ANSWER } from "@/lib/action-result";
import { SHIPPING_BRAND } from "@fe-platform/contract/views/parcels";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button, type ButtonVariant } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

export function ShipOrderButton({
  orderId,
  label = `Giao cho ${SHIPPING_BRAND.vi}`,
  variant = "outline",
  size = "sm",
}: {
  orderId: string;
  label?: string;
  variant?: ButtonVariant;
  size?: "xs" | "sm" | "md";
}) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  async function ship() {
    setError("");
    const ran = await run(() =>
      shipOrderAction(orderId).catch((thrown) => {
        unstable_rethrow(thrown);
        return {
          ok: false as const,
          error: NO_ANSWER,
        };
      }),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setOpen(false);
      toast.success(
        `Đã giao cho ${SHIPPING_BRAND.vi}. Mã vận đơn: ${res.data?.trackingNumber ?? ""}`,
      );
    } else {
      setError(res.error);
    }
  }

  function close() {
    if (pending) return;
    setOpen(false);
    setError("");
  }

  return (
    <>
      <Button size={size} variant={variant} onClick={() => setOpen(true)}>
        {label}
      </Button>
      <Modal
        isOpen={open}
        onClose={close}
        size="sm"
        title={`Giao đơn cho ${SHIPPING_BRAND.vi}?`}
        description={`Đơn #${orderId.slice(0, 8)} sẽ chuyển sang trạng thái Đang giao hàng.`}
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Hủy
            </Button>
            <Button onClick={ship} isLoading={pending}>
              Xác nhận bàn giao
            </Button>
          </>
        }
      >
        {error && <Alert type="error" description={error} />}
      </Modal>
    </>
  );
}
