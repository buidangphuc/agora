"use client";

import { useState } from "react";

import {
  KYC_REJECT_REASONS,
  kycRejectReasonText,
} from "@fe-platform/contract/views/kyc";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { reviewKycAction } from "./kycActions";

export function KycRejectDialog({
  submissionId,
  isOpen,
  onClose,
}: {
  submissionId: string;
  isOpen: boolean;
  onClose: () => void;
}) {
  const [reason, setReason] = useState("");
  const toast = useToast();

  return (
    <ConfirmDialog
      isOpen={isOpen}
      onClose={onClose}
      title="Từ chối hồ sơ xác minh"
      consequence="Người bán xem được lý do và phải nộp hồ sơ mới."
      confirmText="Xác nhận"
      tone="danger"
      disabled={!reason}
      onConfirm={async () => {
        const fd = new FormData();
        fd.set("submissionId", submissionId);
        fd.set("decision", "reject");
        fd.set("reason", reason);
        const res = await reviewKycAction(fd);
        if (res.ok) toast.success(res.message);
        return res;
      }}
    >
      <Select
        label="Lý do"
        value={reason}
        onChange={(e) => setReason(e.target.value)}
        options={[
          { value: "", label: "Chọn lý do" },
          ...KYC_REJECT_REASONS.map((c) => ({
            value: String(c),
            label: kycRejectReasonText(c),
          })),
        ]}
      />
    </ConfirmDialog>
  );
}
