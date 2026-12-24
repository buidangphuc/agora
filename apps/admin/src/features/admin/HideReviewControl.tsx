"use client";

import { useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { HIDE_REASON_MAX, hideReasonError } from "./domain/reviewParams";
import { hideReviewAction } from "./reviewActions";

const fieldClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

export function HideReviewControl({ reviewId }: { reviewId: string }) {
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `hide-review-${reviewId}`;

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
    const invalid = hideReasonError(reason);
    setFieldError(invalid ?? "");
    setError("");
    if (invalid) return;
    const result = await run(() => hideReviewAction(reviewId, reason));
    if (!result.ok) return;
    if (result.value.ok) {
      setOpen(false);
      toast.success(result.value.message);
    } else {
      setError(result.value.error);
    }
  }

  return (
    <>
      <Button size="sm" variant="outline" onClick={show}>
        Ẩn
      </Button>
      <Modal
        isOpen={open}
        onClose={close}
        size="sm"
        title="Ẩn đánh giá"
        description="Đánh giá biến mất khỏi trang sản phẩm và không còn tính vào điểm. Không thể hoàn tác."
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Huỷ
            </Button>
            <Button
              variant="danger"
              onClick={confirm}
              isLoading={pending}
              disabled={pending}
            >
              Ẩn đánh giá
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={`${id}-reason`} className="text-xs">
              Lý do ẩn
            </label>
            <textarea
              id={`${id}-reason`}
              value={reason}
              rows={4}
              maxLength={HIDE_REASON_MAX}
              required
              disabled={pending}
              aria-invalid={fieldError ? true : undefined}
              aria-describedby={fieldError ? `${id}-error` : undefined}
              onChange={(e) => setReason(e.target.value)}
              className={fieldClass}
            />
          </div>
          {fieldError ? (
            <p id={`${id}-error`} className="text-sm text-danger">
              {fieldError}
            </p>
          ) : null}
          {error ? <Alert type="error" description={error} /> : null}
        </div>
      </Modal>
    </>
  );
}
