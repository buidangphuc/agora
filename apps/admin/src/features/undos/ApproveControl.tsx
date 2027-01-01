"use client";

import { decideReturnAction } from "@/features/orders/actions";
import { ConfirmAction } from "@/features/staff/ConfirmAction";

export function ApproveControl({
  returnId,
  label,
}: {
  returnId: string;
  label: string;
}) {
  return (
    <ConfirmAction
      label={label}
      testId="undo-action-approve"
      description="Người mua được trả hàng theo yêu cầu này."
      confirmLabel="Xác nhận duyệt"
      onConfirm={() => decideReturnAction(returnId, "approve")}
    />
  );
}
