"use client";

import { PlanTier } from "@fe-platform/contract/platform/promotion/v1/promotion_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { formatPrice } from "@/components/ui/format";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Modal } from "@fe-platform/ui/adapters/Modal";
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
  const { isRunning: pending, run } = useAsyncAction();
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
    if (pending) return;
    setOpen(false);
    setError("");
  }

  async function confirm() {
    setError("");
    const ran = await run(() => subscribeAction(planId));
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      setOpen(false);
      const activated = res.data;
      if (activated.planId === planId) {
        toast.success(
          `Đã đăng ký gói ${labelOf("planTier", PlanTier[activated.tier])}`,
        );
      } else if (!activated.active) {
        toast.warning("Gói trả phí đã hết hạn. Bạn đang dùng gói Miễn phí.");
      } else if (!upgrade && activated.planId === currentPlanId) {
        toast.success(
          `Sẽ chuyển sang gói đã chọn từ ${formatPeriodEnd(activated.currentPeriodEnd)}`,
        );
      } else {
        toast.warning(
          `Gói đang hoạt động là ${labelOf("planTier", PlanTier[activated.tier])}, không phải gói bạn vừa chọn.`,
        );
      }
    } else {
      setError(res.error);
      toast.error(res.error);
    }
  }

  return (
    <>
      <Button variant="outline" fullWidth onClick={() => setOpen(true)}>
        {label}
      </Button>
      <Modal
        isOpen={open}
        onClose={close}
        size="sm"
        title={`${label} gói`}
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Huỷ
            </Button>
            <Button onClick={confirm} isLoading={pending} disabled={pending}>
              Xác nhận đăng ký
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <p className="text-sm text-text-primary">
            Giá gói: {formatPrice(price)}, trừ từ số dư ví của bạn, gồm cả tiền
            đang giữ.
          </p>
          <p className="text-sm text-text-primary">
            {upgrade
              ? `Nâng cấp có hiệu lực ngay, tính đủ giá gói mới, không hoàn tiền phần còn lại, chu kỳ ${termDays} ngày mới.`
              : `Hạ gói có hiệu lực từ ngày ${formatPeriodEnd(periodEnd ?? "")} (hết chu kỳ hiện tại).`}
          </p>
          {error && <Alert type="error" description={error} />}
          {error === INSUFFICIENT && <Link href="/seller/wallet">Xem ví</Link>}
        </div>
      </Modal>
    </>
  );
}
