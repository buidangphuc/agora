"use client";

import { useAsyncAction } from "@fe-platform/ui";
import React, { useState } from "react";

import type { ViewQuote } from "@/lib/gateway/undos";
import {
  ReturnReason,
  UndoChannel,
} from "@fe-platform/contract/platform/order/v1/order_pb";
import { formatMoney, formatParts } from "@fe-platform/contract/views/money";
import { Button } from "@fe-platform/ui/adapters/Button";
import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { QuoteFailure } from "./QuoteFailure";
import { createReturnRequestAction } from "./actions";
import { useQuote } from "./useQuote";

export const RETURN_REASONS = [
  {
    value: "changed_mind",
    label: "Tôi đổi ý, không muốn nhận hàng nữa",
    code: ReturnReason.CHANGED_MIND,
  },
  {
    value: "defective",
    label: "Sản phẩm bị lỗi / hư hỏng",
    code: ReturnReason.DEFECTIVE,
  },
  {
    value: "wrong_item",
    label: "Giao sai sản phẩm hoặc phân loại",
    code: ReturnReason.WRONG_ITEM,
  },
  {
    value: "other",
    label: "Lý do khác",
    code: ReturnReason.OTHER,
  },
];

const textareaClass =
  "block w-full rounded-lg border border-border-subtle bg-surface-card px-3.5 py-2 text-sm text-text-primary shadow-2xs transition duration-150 placeholder:text-text-disabled focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring disabled:cursor-not-allowed disabled:opacity-50";

const TYPING_PAUSE = 400;
const WHOLE_AMOUNT = /^[1-9]\d*$/;

interface Errors {
  reason?: string;
  detail?: string;
}

export function validateReturnForm(reasonKey: string, detail: string): Errors {
  const errors: Errors = {};
  if (!reasonKey) errors.reason = "Vui lòng chọn lý do trả hàng.";
  if (reasonKey === "other" && !detail.trim()) {
    errors.detail = "Vui lòng mô tả lý do.";
  }
  return errors;
}

/** RMA form in a Modal: the amounts are those of the quote of `order`. */
export function ReturnRequestModal({
  isOpen,
  onClose,
  orderId,
}: {
  isOpen: boolean;
  onClose: () => void;
  orderId: string;
}) {
  const toast = useToast();
  const [reasonKey, setReasonKey] = useState("");
  const [detail, setDetail] = useState("");
  const [typed, setTyped] = useState<string | null>(null);
  const [errors, setErrors] = useState<Errors>({});
  const [failure, setFailure] = useState("");
  const [known, setKnown] = useState<ViewQuote | null>(null);
  const [wasOpen, setWasOpen] = useState(isOpen);
  const { isRunning: pending, run } = useAsyncAction();

  if (wasOpen !== isOpen) {
    setWasOpen(isOpen);
    if (isOpen) {
      setReasonKey("");
      setDetail("");
      setTyped(null);
      setErrors({});
      setFailure("");
      setKnown(null);
    }
  }

  const invalid = typed !== null && !WHOLE_AMOUNT.test(typed);
  const { result, askAgain } = useQuote(
    isOpen && !invalid
      ? { orderId, ask: "newReturn", amount: Number(typed ?? 0) }
      : null,
    typed === null ? 0 : TYPING_PAUSE,
  );
  const quote = result?.status === "ok" ? result.quote : null;
  if (quote && known !== quote) setKnown(quote);

  const limit = known ? known.goodsLeft + known.shippingLeft : undefined;
  const amount = typed ?? (known ? String(known.asked) : "");
  let amountError: string | undefined;
  if (invalid) amountError = "Số tiền hoàn phải lớn hơn 0.";
  else if (result?.status === "refused") amountError = result.error;

  const repeated = result?.status === "refused" && result.error === failure;

  function close() {
    if (!pending) onClose();
  }

  function submit() {
    if (pending || !quote) return;
    const found = validateReturnForm(reasonKey, detail);
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    const chosen = RETURN_REASONS.find((r) => r.value === reasonKey);
    const reason =
      reasonKey === "other" ? detail.trim() : (chosen?.label ?? reasonKey);
    const code = chosen?.code ?? ReturnReason.UNSPECIFIED;
    const value = Number(amount);
    setFailure("");
    void run(async () => {
      const res = await createReturnRequestAction(orderId, reason, value, code);
      if (res.ok) {
        toast.success("Đã gửi yêu cầu trả hàng / hoàn tiền.");
        onClose();
      } else {
        setFailure(res.error);
        toast.error(res.error);
        askAgain();
      }
    });
  }

  return (
    <Modal
      isOpen={isOpen}
      onClose={close}
      size="sm"
      title="Yêu cầu trả hàng / hoàn tiền"
      description="Chọn lý do và số tiền muốn hoàn. Người bán sẽ xem xét và xử lý hoàn tiền."
      footer={
        <>
          <Button variant="outline" disabled={pending} onClick={close}>
            Đóng
          </Button>
          <Button
            data-testid="return-submit"
            isLoading={pending}
            disabled={!quote}
            onClick={submit}
          >
            Gửi yêu cầu trả hàng
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Select
          label="Lý do trả hàng"
          required
          error={errors.reason}
          data-testid="return-reason"
          placeholder="Chọn lý do"
          value={reasonKey}
          disabled={pending}
          options={RETURN_REASONS}
          onChange={(e) => setReasonKey(e.target.value)}
        />

        {reasonKey === "other" && (
          <FormItem
            label="Mô tả lý do"
            required
            status={errors.detail ? "error" : undefined}
            help={errors.detail}
          >
            <textarea
              data-testid="return-reason-detail"
              rows={3}
              value={detail}
              disabled={pending}
              onChange={(e) => setDetail(e.target.value)}
              className={textareaClass}
              placeholder="Sản phẩm bị lỗi, giao sai mẫu…"
            />
          </FormItem>
        )}

        <Input
          required
          label="Số tiền hoàn (₫)"
          error={amountError}
          helperText={
            amountError || limit === undefined
              ? undefined
              : `Tối đa ${formatMoney(limit)}`
          }
          data-testid="return-amount"
          type="number"
          min={0}
          max={limit}
          value={amount}
          disabled={pending}
          onChange={(e) => setTyped(e.target.value)}
        />
        <div aria-live="polite" className="text-sm text-text-secondary">
          {isOpen && !invalid && !result && <p>Đang tính số tiền hoàn…</p>}
          {quote && (
            <>
              <p>Bạn nhận lại {formatParts(quote.money, quote.xu)}.</p>
              {quote.channel === UndoChannel.SELLER_CASH && quote.money > 0 && (
                <p>Người bán trả bạn {formatMoney(quote.money)} tiền mặt.</p>
              )}
            </>
          )}
        </div>
        {result?.status === "unavailable" && (
          <QuoteFailure onRetry={askAgain} />
        )}
        {failure && !repeated && (
          <p role="alert" className="text-sm text-text-primary">
            {failure}
          </p>
        )}
      </div>
    </Modal>
  );
}
