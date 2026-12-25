"use client";

import { useState } from "react";

import { formatPrice } from "@/components/ui/format";
import type { ProviderRefundRow } from "@/lib/gateway/providerRefunds";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { REFUND_NOTE_MAX, refundNoteError } from "./domain/refundParams";
import {
  type ResolveRefundActionResult,
  refundPaidByHandAction,
  retryRefundAction,
} from "./refundActions";

const fieldClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

export function RefundRowControls({ refund }: { refund: ProviderRefundRow }) {
  const [open, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `refund-${refund.id}`;

  async function submit(action: () => Promise<ResolveRefundActionResult>) {
    if (pending) return;
    setError("");
    const result = await run(action);
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setOpen(false);
      toast.success(res.message);
    } else if (res.handled || !open) {
      setOpen(false);
      toast.error(res.error);
    } else {
      setError(res.error);
    }
  }

  function payByHand() {
    const invalid = refundNoteError(note);
    setFieldError(invalid ?? "");
    if (!invalid) void submit(() => refundPaidByHandAction(refund.id, note));
  }

  return (
    <>
      <div className="flex gap-2">
        <Button
          size="sm"
          isLoading={pending && !open}
          disabled={pending}
          onClick={() => submit(() => retryRefundAction(refund.id))}
        >
          Gửi lại
        </Button>
        <Button
          size="sm"
          variant="outline"
          disabled={pending}
          onClick={() => {
            setNote("");
            setError("");
            setFieldError("");
            setOpen(true);
          }}
        >
          Đã trả thủ công
        </Button>
      </div>
      <Modal
        isOpen={open}
        onClose={() => {
          if (!pending) setOpen(false);
        }}
        size="sm"
        title="Ghi nhận trả tiền thủ công"
        description={`Chỉ xác nhận sau khi đã chuyển ${formatPrice(refund.amount)} cho người mua. Hệ thống sẽ không gửi khoản này nữa.`}
        footer={
          <>
            <Button
              variant="outline"
              onClick={() => setOpen(false)}
              disabled={pending}
            >
              Huỷ
            </Button>
            <Button onClick={payByHand} isLoading={pending} disabled={pending}>
              Xác nhận đã trả tiền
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
              maxLength={REFUND_NOTE_MAX}
              required
              aria-invalid={fieldError ? true : undefined}
              aria-describedby={fieldError ? `${id}-error` : undefined}
              onChange={(e) => setNote(e.target.value)}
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
