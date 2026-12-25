"use client";

import { useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import {
  MODERATION_REASON_MAX,
  hideReasonError,
  unhideReasonError,
} from "./domain/reviewParams";
import { hideReviewAction, unhideReviewAction } from "./reviewActions";

const fieldClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

const HIDE = {
  button: "Ẩn",
  title: "Ẩn đánh giá",
  description:
    "Đánh giá biến mất khỏi trang sản phẩm và không còn tính vào điểm. Có thể hiện lại ở mục Đã ẩn.",
  reasonLabel: "Lý do ẩn",
  variant: "danger",
  reasonError: hideReasonError,
  action: hideReviewAction,
} as const;

const UNHIDE = {
  button: "Hiện lại",
  title: "Hiện lại đánh giá",
  description:
    "Đánh giá trở lại trang sản phẩm và lại được tính vào điểm của sản phẩm và của shop.",
  reasonLabel: "Lý do hiện lại",
  variant: "primary",
  reasonError: unhideReasonError,
  action: unhideReviewAction,
} as const;

export function ReviewVisibilityControl({
  reviewId,
  hidden,
}: { reviewId: string; hidden: boolean }) {
  const text = hidden ? UNHIDE : HIDE;
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `review-visibility-${reviewId}`;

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
    const invalid = text.reasonError(reason);
    setFieldError(invalid ?? "");
    setError("");
    if (invalid) return;
    const result = await run(() => text.action(reviewId, reason));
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
        {text.button}
      </Button>
      <Modal
        isOpen={open}
        onClose={close}
        size="sm"
        title={text.title}
        description={text.description}
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Huỷ
            </Button>
            <Button
              variant={text.variant}
              onClick={confirm}
              isLoading={pending}
              disabled={pending}
            >
              {text.title}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={`${id}-reason`} className="text-xs">
              {text.reasonLabel}
            </label>
            <textarea
              id={`${id}-reason`}
              value={reason}
              rows={4}
              maxLength={MODERATION_REASON_MAX}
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
