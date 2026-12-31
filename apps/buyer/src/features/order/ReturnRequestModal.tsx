"use client";

import { useAsyncAction } from "@fe-platform/ui";
import React, { useState } from "react";

import type { ViewOrderReturn } from "@/lib/gateway/orders";
import { ReturnReason } from "@fe-platform/contract/platform/order/v1/order_pb";
import { Button } from "@fe-platform/ui/adapters/Button";
import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { Input } from "@fe-platform/ui/adapters/Input";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { createReturnRequestAction } from "./actions";
import { refundPartsText, splitRefund } from "./domain/refundParts";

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

interface Errors {
  reason?: string;
  detail?: string;
  amount?: string;
}

export function validateReturnForm(
  reasonKey: string,
  detail: string,
  amount: number,
  orderTotal: number,
): Errors {
  const errors: Errors = {};
  if (!reasonKey) errors.reason = "Vui lòng chọn lý do trả hàng.";
  if (reasonKey === "other" && !detail.trim()) {
    errors.detail = "Vui lòng mô tả lý do.";
  }
  if (!(amount > 0)) {
    errors.amount = "Số tiền hoàn phải lớn hơn 0.";
  } else if (amount > orderTotal) {
    errors.amount = "Số tiền hoàn không được vượt quá tổng đơn hàng.";
  }
  return errors;
}

/** RMA form in a Modal: validation inline, pending state, toasts. */
export function ReturnRequestModal({
  isOpen,
  onClose,
  orderId,
  orderTotal,
  limit = orderTotal,
  money = orderTotal,
  xu = 0,
  onCreated,
}: {
  isOpen: boolean;
  onClose: () => void;
  orderId: string;
  /** The order value, money and xu. */
  orderTotal: number;
  limit?: number;
  money?: number;
  xu?: number;
  onCreated: (ret: ViewOrderReturn) => void;
}) {
  const toast = useToast();
  const [reasonKey, setReasonKey] = useState("");
  const [detail, setDetail] = useState("");
  const [amount, setAmount] = useState(String(limit));
  const [errors, setErrors] = useState<Errors>({});
  const { isRunning: pending, run } = useAsyncAction();

  const back = refundPartsText(splitRefund({ money, xu }, Number(amount)));

  function close() {
    if (!pending) onClose();
  }

  function submit() {
    if (pending) return;
    const value = Number(amount);
    const found = validateReturnForm(reasonKey, detail, value, limit);
    setErrors(found);
    if (Object.keys(found).length > 0) return;

    const chosen = RETURN_REASONS.find((r) => r.value === reasonKey);
    const reason =
      reasonKey === "other" ? detail.trim() : (chosen?.label ?? reasonKey);
    const code = chosen?.code ?? ReturnReason.UNSPECIFIED;
    void run(async () => {
      const res = await createReturnRequestAction(orderId, reason, value, code);
      if (res.ok && res.data) {
        toast.success("Đã gửi yêu cầu trả hàng / hoàn tiền.");
        onCreated(res.data);
        onClose();
      } else if (!res.ok) {
        toast.error(res.error);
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
          error={errors.amount}
          helperText={
            errors.amount
              ? undefined
              : `Tối đa ${limit.toLocaleString("vi-VN")}₫`
          }
          data-testid="return-amount"
          type="number"
          min={0}
          max={limit}
          value={amount}
          disabled={pending}
          onChange={(e) => setAmount(e.target.value)}
        />
        {xu > 0 && back !== "" && (
          <p className="text-sm text-text-secondary">{back}</p>
        )}
      </div>
    </Modal>
  );
}
