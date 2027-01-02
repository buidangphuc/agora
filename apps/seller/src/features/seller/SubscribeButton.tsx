"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { formatMoney } from "@fe-platform/ui";
import { useState } from "react";

import { Button } from "@fe-platform/ui/adapters/Button";
import { ConfirmDialog } from "@fe-platform/ui/adapters/ConfirmDialog";
import { Link } from "@fe-platform/ui/adapters/Link";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { subscribeAction } from "./actions";
import { formatPeriodEnd } from "./domain/periodEnd";

export type PlanDirection = "upgrade" | "downgrade" | "current";

const INSUFFICIENT = "Số dư ví không đủ để trả gói này.";

export function SubscribeButton({
  planId,
  price,
  termDays,
  direction,
  currentPlanId,
  periodEnd,
}: {
  planId: string;
  price: number;
  termDays: number;
  direction: PlanDirection;
  currentPlanId: string;
  periodEnd?: string;
}) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const toast = useToast();

  if (direction === "current") {
    return (
      <Button variant="outline" fullWidth disabled aria-disabled="true">
        Gói hiện tại
      </Button>
    );
  }

  const upgrade = direction === "upgrade";
  const label = upgrade ? "Nâng cấp" : "Hạ gói";

  function close() {
    setOpen(false);
    setError("");
  }

  async function confirm() {
    setError("");
    const res = await subscribeAction(planId);
    if (res.ok) {
      const activated = res.data;
      if (activated.planId === planId) {
        toast.success(`Đã đăng ký gói ${labelOf("planTier", activated.tier)}`);
      } else if (!activated.active) {
        toast.warning("Gói trả phí đã hết hạn. Bạn đang dùng gói Miễn phí.");
      } else if (!upgrade && activated.planId === currentPlanId) {
        toast.success(
          `Sẽ chuyển sang gói đã chọn từ ${formatPeriodEnd(activated.currentPeriodEnd)}`,
        );
      } else {
        toast.warning(
          `Gói đang hoạt động là ${labelOf("planTier", activated.tier)}, không phải gói bạn vừa chọn.`,
        );
      }
    } else {
      setError(res.error);
    }
    return res;
  }

  return (
    <>
      <Button variant="outline" fullWidth onClick={() => setOpen(true)}>
        {label}
      </Button>
      <ConfirmDialog
        isOpen={open}
        onClose={close}
        title={`${label} gói`}
        consequence={`Giá gói: ${formatMoney(price)}, trừ từ số dư ví của bạn, gồm cả tiền đang giữ.`}
        confirmText="Xác nhận đăng ký"
        onConfirm={confirm}
      >
        <p className="text-sm text-text-primary">
          {upgrade
            ? `Nâng cấp có hiệu lực ngay, tính đủ giá gói mới, không hoàn tiền phần còn lại, chu kỳ ${termDays} ngày mới.`
            : `Hạ gói có hiệu lực từ ngày ${formatPeriodEnd(periodEnd ?? "")} (hết chu kỳ hiện tại).`}
        </p>
        {error === INSUFFICIENT && <Link href="/seller/wallet">Xem ví</Link>}
      </ConfirmDialog>
    </>
  );
}
