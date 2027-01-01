"use client";

import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { ConfirmAction } from "@/features/staff/ConfirmAction";

import { retryUndoBookingAction } from "./actions";

export function RetryBookingControl({
  undoId,
  label,
}: {
  undoId: string;
  label: string;
}) {
  const toast = useToast();
  return (
    <ConfirmAction
      label={label}
      testId="undo-action-retry-booking"
      description="Gửi lại khoản hoàn này sang thanh toán. Không có gì được ghi hai lần."
      confirmLabel="Xác nhận ghi sổ lại"
      onConfirm={async () => {
        const res = await retryUndoBookingAction(undoId);
        if (res.ok) toast.success(res.data.message);
        else toast.error(res.error);
        return res;
      }}
    />
  );
}
