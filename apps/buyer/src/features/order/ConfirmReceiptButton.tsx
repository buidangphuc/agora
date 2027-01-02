"use client";

import { useRouter } from "next/navigation";
import React, { useRef, useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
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
  const router = useRouter();
  const [open, setOpen] = useState(false);
  const refused = useRef(false);

  async function confirm() {
    const res = await confirmReceiptAction(orderId);
    refused.current = !res.ok;
    if (res.ok) toast.success("Đã xác nhận nhận hàng.");
    return res;
  }

  function close() {
    setOpen(false);
    if (refused.current) router.refresh();
    refused.current = false;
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
      <ConfirmDialog
        isOpen={open}
        onClose={close}
        title="Xác nhận nhận hàng"
        consequence="Xác nhận bạn đã nhận được hàng? Đơn hàng sẽ được hoàn thành."
        confirmText="Đã nhận đủ hàng"
        onConfirm={confirm}
      />
    </>
  );
}
