"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useState } from "react";

import { closeCashClaimAction } from "./actions";
import { CASH_NOTE_MAX, cashNoteError } from "./domain/orderRules";

const TITLE = "Đóng khoản tiền mặt";

export function CloseCashControl({ returnId }: { returnId: string }) {
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `cash-close-${returnId}`;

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
    const ran = await run(() => closeCashClaimAction(returnId, note));
    if (!ran.ok) return;
    const res = ran.value;
    if (!res.ok) {
      setError(res.error);
      toast.error(res.error);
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
        data-testid="undo-action-close-cash"
      >
        {TITLE}
      </Button>
      {open ? (
        <Modal
          isOpen
          onClose={close}
          size="sm"
          title={TITLE}
          description="Người mua sẽ không còn được xác nhận khoản này. Không thể hoàn tác."
          footer={
            <>
              <Button variant="outline" onClick={close} disabled={pending}>
                Huỷ
              </Button>
              <Button onClick={submit} isLoading={pending} disabled={pending}>
                Xác nhận
              </Button>
            </>
          }
        >
          <div className="space-y-3">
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
