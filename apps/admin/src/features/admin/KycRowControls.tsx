"use client";

import { useState } from "react";

import type { KycSubmissionView } from "@/lib/gateway/kyc";
import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { KycRejectDialog } from "./KycRejectDialog";
import { reviewKycAction } from "./kycActions";

export function KycRowControls({
  item,
  documentChanged,
  allOpened,
  onChanged,
}: {
  item: KycSubmissionView;
  documentChanged: boolean;
  allOpened: boolean;
  onChanged: (error: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [approving, setApproving] = useState(false);
  const toast = useToast();

  return (
    <div className="space-y-1">
      <div className="flex flex-col items-start gap-2">
        {documentChanged ? null : (
          <Button
            size="sm"
            onClick={() => setApproving(true)}
            disabled={!allOpened}
          >
            Duyệt
          </Button>
        )}
        <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
          Từ chối
        </Button>
      </div>
      {documentChanged || allOpened ? null : (
        <p className="text-xs text-text-secondary">
          Mở đủ tài liệu trước khi duyệt.
        </p>
      )}
      <ConfirmDialog
        isOpen={approving}
        onClose={() => setApproving(false)}
        title="Duyệt hồ sơ xác minh"
        consequence="Người bán được gắn huy hiệu đã xác minh."
        facts={[{ label: "Mã hồ sơ", value: item.id }]}
        confirmText="Xác nhận duyệt"
        onConfirm={async () => {
          const fd = new FormData();
          fd.set("submissionId", item.id);
          fd.set("decision", "approve");
          const res = await reviewKycAction(fd);
          if (res.ok) toast.success(res.message);
          else if (res.documentChanged) {
            onChanged(res.error);
            return { ok: true };
          }
          return res;
        }}
      />
      <KycRejectDialog
        submissionId={item.id}
        isOpen={open}
        onClose={() => setOpen(false)}
      />
    </div>
  );
}
