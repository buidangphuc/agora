"use client";

import { useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { setShopSuspensionAction } from "./actions";
import { SHOP_REASON_MAX, shopReasonError } from "./domain/shopParams";

export function ShopRowControls({
  shopId,
  name,
  suspended,
}: {
  shopId: string;
  name: string;
  suspended: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `shop-${shopId}`;
  const label = suspended ? "Bỏ tạm dừng" : "Tạm dừng";

  function show() {
    setReason("");
    setFieldError("");
    setError("");
    setOpen(true);
  }

  function close() {
    if (!pending) setOpen(false);
  }

  async function submit() {
    if (pending) return;
    const invalid = suspended ? null : shopReasonError(reason);
    setFieldError(invalid ?? "");
    setError("");
    if (invalid) return;
    const result = await run(() =>
      setShopSuspensionAction(shopId, !suspended, reason),
    );
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setOpen(false);
      toast.success(res.message);
    } else {
      setError(res.error);
    }
  }

  return (
    <>
      <Button size="sm" variant="outline" onClick={show}>
        {label}
      </Button>
      {open ? (
        <Modal
          isOpen
          onClose={close}
          size="sm"
          title={`${label} cửa hàng ${name}`}
          description={
            suspended
              ? "Sản phẩm được bán lại nếu chủ cửa hàng không đóng cửa hàng và tài khoản không bị hạn chế."
              : "Sản phẩm của cửa hàng ngừng bán cho đến khi bỏ tạm dừng. Chủ cửa hàng xem được lý do."
          }
          footer={
            <>
              <Button variant="outline" onClick={close} disabled={pending}>
                Huỷ
              </Button>
              <Button onClick={submit} isLoading={pending} disabled={pending}>
                {label}
              </Button>
            </>
          }
        >
          <div className="space-y-3">
            {suspended ? null : (
              <div className="flex flex-col gap-1">
                <label htmlFor={`${id}-reason`} className="text-xs">
                  Lý do
                </label>
                <textarea
                  id={`${id}-reason`}
                  value={reason}
                  maxLength={SHOP_REASON_MAX}
                  required
                  aria-invalid={fieldError ? true : undefined}
                  aria-describedby={fieldError ? `${id}-error` : undefined}
                  onChange={(e) => setReason(e.target.value)}
                  className="w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary"
                />
              </div>
            )}
            {fieldError ? (
              <p id={`${id}-error`} className="text-sm text-danger">
                {fieldError}
              </p>
            ) : null}
            {error ? <Alert type="error" description={error} /> : null}
          </div>
        </Modal>
      ) : null}
    </>
  );
}
