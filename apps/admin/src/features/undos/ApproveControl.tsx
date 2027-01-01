"use client";

import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { decideReturnAction } from "@/features/orders/actions";
import { ConfirmAction } from "@/features/staff/ConfirmAction";

export function ApproveControl({
  returnId,
  label,
}: {
  returnId: string;
  label: string;
}) {
  const toast = useToast();
  return (
    <ConfirmAction
      label={label}
      testId="undo-action-approve"
      description="Người mua được trả hàng theo yêu cầu này."
      confirmLabel="Xác nhận duyệt"
      onConfirm={async () => {
        const res = await decideReturnAction(returnId, "approve");
        if (!res.ok) toast.error(res.error);
        return res;
      }}
    />
  );
}
