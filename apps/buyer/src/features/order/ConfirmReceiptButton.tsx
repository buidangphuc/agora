"use client";

import { useAsyncAction } from "@fe-platform/ui";
import React, { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { confirmReceiptAction } from "./actions";

/** "Đã nhận được hàng" on a shipped order; confirms in a dialog first. */
export function ConfirmReceiptButton({
  orderId,
  size = "sm",
}: {
  orderId: string;
  size?: "xs" | "sm" | "md";
}) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();

  function close() {
    if (!pending) setOpen(false);
  }

  function confirm() {
    if (pending) return;
    void run(async () => {
      const res = await confirmReceiptAction(orderId);
      if (res.ok) {
        toast.success("Đã xác nhận nhận hàng.");
        setOpen(false);
      } else {
        toast.error(res.error);
      }
    });
  }

  return (
    <>
      <Button
        variant="outline"
        size={size}
        fullWidth="mobile"
        onClick={() => setOpen(true)}
      >
        Đã nhận được hàng
      </Button>
      <Modal
        isOpen={open}
        onClose={close}
        size="sm"
        title="Xác nhận nhận hàng"
        description="Xác nhận bạn đã nhận được hàng? Đơn hàng sẽ được hoàn thành."
        footer={
          <>
            <Button variant="outline" disabled={pending} onClick={close}>
              Chưa
            </Button>
            <Button
              data-testid="receipt-confirm"
              isLoading={pending}
              onClick={confirm}
            >
              Xác nhận
            </Button>
          </>
        }
      >
        {null}
      </Modal>
    </>
  );
}
