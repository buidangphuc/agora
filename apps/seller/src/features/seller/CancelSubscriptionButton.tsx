"use client";

import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { cancelSubscriptionAction } from "./actions";
import { formatPeriodEnd } from "./domain/periodEnd";

export function CancelSubscriptionButton({
  paid,
  autoRenew,
  periodEnd,
}: {
  paid: boolean;
  autoRenew: boolean;
  periodEnd?: string;
}) {
  const [open, setOpen] = useState(false);
  const toast = useToast();

  if (!paid) return null;
  const end = formatPeriodEnd(periodEnd ?? "");
  if (!autoRenew) {
    return (
      <p className="text-sm text-text-secondary">
        Sẽ chuyển về Miễn phí ngày {end}
      </p>
    );
  }

  async function confirm() {
    const res = await cancelSubscriptionAction();
    if (res.ok) toast.success("Đã hủy gia hạn");
    return res;
  }

  return (
    <>
      <Button variant="outline" fullWidth onClick={() => setOpen(true)}>
        Hủy gia hạn
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={() => setOpen(false)}
        title="Hủy gia hạn?"
        consequence={`Gói vẫn dùng được đến ngày ${end}, sau đó chuyển về Miễn phí.`}
        confirmText="Xác nhận hủy gia hạn"
        tone="danger"
        onConfirm={confirm}
      />
    </>
  );
}
