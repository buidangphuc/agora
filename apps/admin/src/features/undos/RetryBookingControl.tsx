"use client";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { retryUndoBookingAction } from "./actions";

export function RetryBookingControl({
  undoId,
  label,
}: {
  undoId: string;
  label: string;
}) {
  const [open, setOpen] = useState(false);
  const toast = useToast();
  return (
    <>
      <Button
        type="button"
        variant="secondary"
        onClick={() => setOpen(true)}
        data-testid="undo-action-retry-booking"
      >
        {label}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title={label}
        consequence="Gửi lại khoản hoàn này sang thanh toán. Không có gì được ghi hai lần."
        confirmText="Xác nhận ghi sổ lại"
        onConfirm={async () => {
          const res = await retryUndoBookingAction(undoId);
          if (res.ok) toast.success(res.data.message);
          else toast.error(res.error);
          return res;
        }}
      />
    </>
  );
}
