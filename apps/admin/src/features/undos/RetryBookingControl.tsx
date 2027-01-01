"use client";

import { ConfirmAction } from "@/features/staff/ConfirmAction";

import { retryUndoBookingAction } from "./actions";

export function RetryBookingControl({
  undoId,
  label,
}: {
  undoId: string;
  label: string;
}) {
  return (
    <ConfirmAction
      label={label}
      testId="undo-action-retry-booking"
      description="Gửi lại khoản hoàn này sang thanh toán. Không có gì được ghi hai lần."
      confirmLabel="Xác nhận ghi sổ lại"
      onConfirm={() => retryUndoBookingAction(undoId)}
    />
  );
}
