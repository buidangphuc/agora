"use client";

import { useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { formatPrice } from "@/components/ui/format";

import {
  REFUND_REASON_MAX,
  isRefundAmount,
  refundReasonError,
} from "./domain/financeParams";
import { refundPaymentAction } from "./paymentActions";

const fieldClass =
  "w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary";

const NO_ANSWER =
  "Chưa nhận được kết quả. Vui lòng thử lại ngay trên biểu mẫu này để không hoàn tiền hai lần. Nếu đã đóng, hãy tải lại trang và kiểm tra các lần hoàn tiền trước.";

export function RefundPaymentForm({
  paymentId,
  remainder,
}: {
  paymentId: string;
  remainder: number;
}) {
  const [refundId, setRefundId] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [amount, setAmount] = useState("");
  const [reason, setReason] = useState("");
  const [amountError, setAmountError] = useState("");
  const [reasonError, setReasonError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `refund-payment-${paymentId}`;
  const value = /^\d+$/.test(amount.trim()) ? Number(amount.trim()) : 0;

  function open() {
    setRefundId(globalThis.crypto.randomUUID());
    setConfirming(false);
    setAmount("");
    setReason("");
    setAmountError("");
    setReasonError("");
    setError("");
  }

  function close() {
    if (!pending) setRefundId(null);
  }

  function review() {
    const wrongAmount =
      isRefundAmount(value) && value <= remainder
        ? ""
        : `Số tiền là số đồng nguyên từ ${formatPrice(1)} đến ${formatPrice(remainder)}.`;
    const wrongReason = refundReasonError(reason) ?? "";
    setAmountError(wrongAmount);
    setReasonError(wrongReason);
    if (!wrongAmount && !wrongReason) {
      setError("");
      setConfirming(true);
    }
  }

  async function submit() {
    if (pending || refundId === null) return;
    setError("");
    const result = await run(() =>
      refundPaymentAction(paymentId, refundId, value, reason),
    );
    if (!result.ok) {
      setError(NO_ANSWER);
      return;
    }
    const res = result.value;
    if (res.ok) {
      setRefundId(null);
      toast.success(res.message);
      return;
    }
    if (res.stale) toast.error(res.error);
    setError(res.error);
  }

  return (
    <>
      <Button onClick={open}>Hoàn tiền</Button>
      <Modal
        isOpen={refundId !== null}
        onClose={close}
        size="sm"
        title="Hoàn tiền thanh toán"
        description={`Còn hoàn được tối đa ${formatPrice(remainder)}.`}
        footer={
          confirming ? (
            <>
              <Button
                variant="outline"
                onClick={() => setConfirming(false)}
                disabled={pending}
              >
                Quay lại
              </Button>
              <Button onClick={submit} isLoading={pending} disabled={pending}>
                Xác nhận hoàn tiền
              </Button>
            </>
          ) : (
            <>
              <Button variant="outline" onClick={close}>
                Huỷ
              </Button>
              <Button onClick={review}>Hoàn tiền</Button>
            </>
          )
        }
      >
        <div className="space-y-3">
          {confirming ? (
            <p>
              Hoàn <strong>{formatPrice(value)}</strong> cho người mua? Thao tác
              không hoàn tác được.
            </p>
          ) : (
            <>
              <div className="flex flex-col gap-1">
                <label htmlFor={`${id}-amount`} className="text-xs">
                  Số tiền (đồng)
                </label>
                <input
                  id={`${id}-amount`}
                  inputMode="numeric"
                  value={amount}
                  required
                  aria-invalid={amountError ? true : undefined}
                  aria-describedby={
                    amountError ? `${id}-amount-error` : undefined
                  }
                  onChange={(e) => setAmount(e.target.value)}
                  className={fieldClass}
                />
                {amountError ? (
                  <p id={`${id}-amount-error`} className="text-sm text-danger">
                    {amountError}
                  </p>
                ) : null}
              </div>
              <div className="flex flex-col gap-1">
                <label htmlFor={`${id}-reason`} className="text-xs">
                  Lý do
                </label>
                <textarea
                  id={`${id}-reason`}
                  value={reason}
                  maxLength={REFUND_REASON_MAX}
                  required
                  aria-invalid={reasonError ? true : undefined}
                  aria-describedby={
                    reasonError ? `${id}-reason-error` : undefined
                  }
                  onChange={(e) => setReason(e.target.value)}
                  className={fieldClass}
                />
                {reasonError ? (
                  <p id={`${id}-reason-error`} className="text-sm text-danger">
                    {reasonError}
                  </p>
                ) : null}
              </div>
            </>
          )}
          {error ? <Alert type="error" description={error} /> : null}
        </div>
      </Modal>
    </>
  );
}
