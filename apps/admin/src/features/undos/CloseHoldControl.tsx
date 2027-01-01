"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import {
  CASH_NOTE_MAX,
  cashNoteError,
} from "@/features/orders/domain/orderRules";

import { closeDisputeHoldAction } from "./actions";
import { disputeHref } from "./domain/queues";
import { useHeldDispute } from "./useHeldDispute";

export function CloseHoldControl({
  orderId,
  returnId,
  label,
}: {
  orderId: string;
  returnId: string;
  label: string;
}) {
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const { result, again } = useHeldDispute(orderId, returnId, open);
  const toast = useToast();
  const id = `hold-close-${returnId}`;
  const free = result?.status === "none";

  function show() {
    setNote("");
    setFieldError("");
    setError("");
    setOpen(true);
  }

  function close() {
    if (!pending) setOpen(false);
  }

  async function submit() {
    if (pending) return;
    const invalid = cashNoteError(note);
    setFieldError(invalid ?? "");
    setError("");
    if (invalid) return;
    const ran = await run(() =>
      closeDisputeHoldAction(orderId, returnId, note),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (!res.ok) {
      setError(res.error);
      toast.error(res.error);
      again();
      return;
    }
    setOpen(false);
    toast.success(res.data.message);
  }

  return (
    <>
      <Button
        type="button"
        variant="secondary"
        onClick={show}
        data-testid="undo-action-close-hold"
      >
        {label}
      </Button>
      {open ? (
        <Modal
          isOpen
          onClose={close}
          size="sm"
          title={label}
          description={
            free
              ? "Chưa thấy khiếu nại nào đang mở cho yêu cầu này. Tiền của người bán không còn bị giữ vì khoản này, và người mua có lại thời gian khiếu nại còn dư."
              : undefined
          }
          footer={
            <>
              <Button variant="outline" onClick={close} disabled={pending}>
                Huỷ
              </Button>
              {free ? (
                <Button onClick={submit} isLoading={pending} disabled={pending}>
                  Xác nhận
                </Button>
              ) : null}
            </>
          }
        >
          <div className="space-y-3">
            {result === null ? (
              <output className="block text-sm text-text-secondary">
                Đang kiểm tra khiếu nại của đơn này.
              </output>
            ) : null}
            {result?.status === "open" ? (
              <>
                <p className="text-sm">
                  Khiếu nại này đã được lưu. Hãy xử lý khiếu nại thay vì đóng
                  khoản giữ.
                </p>
                <Link
                  href={disputeHref(result.disputeId)}
                  variant="secondary"
                  size="sm"
                >
                  Xem khiếu nại
                </Link>
              </>
            ) : null}
            {result?.status === "unknown" ? (
              <>
                <Alert
                  type="error"
                  description="Chưa kiểm tra được khiếu nại. Hãy thử lại."
                />
                <Button type="button" variant="secondary" onClick={again}>
                  Thử lại
                </Button>
              </>
            ) : null}
            {free ? (
              <div className="flex flex-col gap-1">
                <label htmlFor={`${id}-note`} className="text-xs">
                  Ghi chú
                </label>
                <textarea
                  id={`${id}-note`}
                  value={note}
                  maxLength={CASH_NOTE_MAX}
                  required
                  aria-invalid={fieldError ? true : undefined}
                  aria-describedby={fieldError ? `${id}-error` : undefined}
                  onChange={(e) => setNote(e.target.value)}
                  className="w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary"
                />
              </div>
            ) : null}
            {fieldError ? (
              <p id={`${id}-error`} className="text-sm text-danger">
                {fieldError}
              </p>
            ) : null}
            {free && error ? <Alert type="error" description={error} /> : null}
          </div>
        </Modal>
      ) : null}
    </>
  );
}
