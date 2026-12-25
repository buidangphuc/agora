"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import type { KycSubmissionView } from "@/lib/gateway/kyc";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { KycRejectDialog } from "./KycRejectDialog";
import { reviewKycAction } from "./kycActions";

export function KycRowControls({
  item,
  documentChanged,
  onChanged,
}: {
  item: KycSubmissionView;
  documentChanged: boolean;
  onChanged: (error: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  async function approve() {
    if (pending) return;
    const fd = new FormData();
    fd.set("submissionId", item.id);
    fd.set("decision", "approve");
    const result = await run(() => reviewKycAction(fd));
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) toast.success(res.message);
    else if (res.documentChanged) onChanged(res.error);
    else toast.error(res.error);
  }

  return (
    <>
      <div className="flex gap-2">
        {documentChanged ? null : (
          <Button size="sm" onClick={approve} disabled={pending}>
            Duyệt
          </Button>
        )}
        <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
          Từ chối
        </Button>
      </div>
      <KycRejectDialog
        submissionId={item.id}
        isOpen={open}
        onClose={() => setOpen(false)}
      />
    </>
  );
}
