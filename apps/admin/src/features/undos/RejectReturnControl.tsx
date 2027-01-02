"use client";

import { ReturnRejectReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { decideReturnAction } from "@/features/orders/actions";
import { REJECT_REASONS } from "@/features/orders/domain/orderRules";

const OPTIONS = [
  { value: "", label: "Chọn lý do" },
  ...REJECT_REASONS.map((reason) => ({
    value: String(reason),
    label: labelOf("returnRejectReason", ReturnRejectReason[reason]),
  })),
];

export function RejectReturnControl({
  returnId,
  label,
}: {
  returnId: string;
  label: string;
}) {
  const [open, setOpen] = useState(false);
  const toast = useToast();
  const [reason, setReason] = useState("");

  return (
    <>
      <Button
        type="button"
        variant="danger"
        onClick={() => {
          setReason("");
          setOpen(true);
        }}
        data-testid="undo-action-reject"
      >
        {label}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title={label}
        consequence="Yêu cầu bị từ chối. Người mua được biết lý do."
        confirmText="Xác nhận từ chối"
        tone="danger"
        disabled={!reason}
        onConfirm={async () => {
          const res = await decideReturnAction(
            returnId,
            "reject",
            Number(reason),
          );
          if (!res.ok) toast.error(res.error);
          return res;
        }}
      >
        <Select
          label="Lý do từ chối"
          options={OPTIONS}
          value={reason}
          required
          onChange={(e) => setReason(e.target.value)}
        />
      </ConfirmDialog>
    </>
  );
}
