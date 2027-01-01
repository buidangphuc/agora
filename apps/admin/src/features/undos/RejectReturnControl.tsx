"use client";

import { ReturnRejectReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { labelOf } from "@fe-platform/contract/views/labels";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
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
  const [reason, setReason] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  function show() {
    setReason("");
    setFieldError("");
    setError("");
    setOpen(true);
  }

  function close() {
    if (!pending) setOpen(false);
  }

  async function confirm() {
    if (pending) return;
    setError("");
    setFieldError(reason ? "" : "Vui lòng chọn lý do từ chối.");
    if (!reason) return;
    const ran = await run(() =>
      decideReturnAction(returnId, "reject", Number(reason)),
    );
    if (!ran.ok) return;
    if (!ran.value.ok) {
      setError(ran.value.error);
      toast.error(ran.value.error);
      return;
    }
    setOpen(false);
  }

  return (
    <>
      <Button
        type="button"
        variant="danger"
        onClick={show}
        data-testid="undo-action-reject"
      >
        {label}
      </Button>
      {open ? (
        <Modal
          isOpen
          onClose={close}
          title={label}
          description="Yêu cầu trả hàng bị từ chối. Người mua được biết lý do."
          footer={
            <>
              <Button variant="outline" onClick={close} disabled={pending}>
                Quay lại
              </Button>
              <Button
                variant="danger"
                onClick={confirm}
                isLoading={pending}
                disabled={pending}
              >
                Xác nhận từ chối
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            <Select
              label="Lý do từ chối"
              options={OPTIONS}
              value={reason}
              required
              error={fieldError || undefined}
              onChange={(e) => setReason(e.target.value)}
            />
            {error ? <Alert type="error" description={error} /> : null}
          </div>
        </Modal>
      ) : null}
    </>
  );
}
