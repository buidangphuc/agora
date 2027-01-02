"use client";

import { ReturnRejectReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import {
  ConfirmDialog,
  type ConfirmResult,
} from "@fe-platform/ui/adapters/ConfirmDialog";
import { Select } from "@fe-platform/ui/adapters/Select";
import React, { useState } from "react";

const OPTIONS = [
  ReturnRejectReason.NOT_AS_CLAIMED,
  ReturnRejectReason.GOODS_USED,
  ReturnRejectReason.NOT_ENOUGH_PROOF,
  ReturnRejectReason.SETTLED_WITH_BUYER,
  ReturnRejectReason.OTHER,
].map((reason) => ({
  value: String(reason),
  label: labelOf("returnRejectReason", ReturnRejectReason[reason]),
}));

export function RejectReturnDialog({
  onClose,
  onConfirm,
}: {
  onClose: () => void;
  onConfirm: (reason: ReturnRejectReason) => Promise<ConfirmResult>;
}) {
  const [reason, setReason] = useState("");

  return (
    <ConfirmDialog
      isOpen
      onClose={onClose}
      title="Từ chối yêu cầu?"
      consequence="Người mua đọc được lý do này."
      confirmText="Xác nhận từ chối"
      tone="danger"
      disabled={reason === ""}
      onConfirm={() => onConfirm(Number(reason) as ReturnRejectReason)}
    >
      <Select
        label="Lý do từ chối"
        placeholder="Chọn lý do"
        value={reason}
        options={OPTIONS}
        onChange={(e) => setReason(e.target.value)}
      />
    </ConfirmDialog>
  );
}
