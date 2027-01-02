"use client";

import { ReturnRejectReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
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
  isRunning,
  error,
  onClose,
  onConfirm,
}: {
  isRunning: boolean;
  error?: string;
  onClose: () => void;
  onConfirm: (reason: ReturnRejectReason) => void;
}) {
  const [reason, setReason] = useState("");
  const [missing, setMissing] = useState(false);

  function confirm() {
    if (reason === "") setMissing(true);
    else onConfirm(Number(reason) as ReturnRejectReason);
  }

  return (
    <Modal
      isOpen
      onClose={onClose}
      size="sm"
      title="Từ chối yêu cầu?"
      description="Người mua đọc được lý do này."
      footer={
        <>
          <Button variant="outline" disabled={isRunning} onClick={onClose}>
            Huỷ
          </Button>
          <Button
            data-testid="return-reject-confirm"
            isLoading={isRunning}
            onClick={confirm}
          >
            Xác nhận từ chối
          </Button>
        </>
      }
    >
      <Select
        label="Lý do từ chối"
        placeholder="Chọn lý do"
        value={reason}
        options={OPTIONS}
        error={missing ? "Hãy chọn lý do từ chối." : undefined}
        onChange={(e) => {
          setReason(e.target.value);
          setMissing(false);
        }}
      />
      {error && (
        <p role="alert" className="mt-2 text-sm text-danger">
          {error}
        </p>
      )}
    </Modal>
  );
}
