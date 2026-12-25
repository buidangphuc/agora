"use client";

import { useAsyncAction } from "@fe-platform/ui";
import React, { useState } from "react";

import type { ViewDispute } from "@/lib/gateway/disputes";
import { Button } from "@fe-platform/ui/adapters/Button";
import { FormItem } from "@fe-platform/ui/adapters/FormItem";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { createDisputeAction } from "./actions";

const MAX_REASON = 1000;

const textareaClass =
  "block w-full rounded-lg border border-border-subtle bg-surface-card px-3.5 py-2 text-sm text-text-primary shadow-2xs transition duration-150 placeholder:text-text-disabled focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring disabled:cursor-not-allowed disabled:opacity-50";

export function EscalateDisputeModal({
  isOpen,
  onClose,
  orderId,
  sellerId,
  returnId,
  title = "Khiếu nại lên Agora",
  description = "Mô tả vì sao bạn không đồng ý với quyết định của người bán.",
  onCreated,
}: {
  isOpen: boolean;
  onClose: () => void;
  orderId: string;
  sellerId: string;
  returnId: string;
  title?: string;
  description?: string;
  onCreated: (dispute: ViewDispute) => void;
}) {
  const toast = useToast();
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | undefined>();
  const { isRunning: pending, run } = useAsyncAction();

  function close() {
    if (!pending) onClose();
  }

  function submit() {
    if (pending) return;
    const trimmed = reason.trim();
    if (!trimmed) {
      setError("Vui lòng nhập lý do khiếu nại.");
      return;
    }
    if (trimmed.length > MAX_REASON) {
      setError("Lý do tối đa 1000 ký tự.");
      return;
    }
    setError(undefined);
    void run(async () => {
      const res = await createDisputeAction({
        orderId,
        defendantId: sellerId,
        returnId,
        reason: trimmed,
      });
      if (res.ok && res.data) {
        toast.success("Đã gửi khiếu nại lên Agora.");
        onCreated(res.data);
        onClose();
      } else if (!res.ok) {
        setError(res.error);
      }
    });
  }

  return (
    <Modal
      isOpen={isOpen}
      onClose={close}
      size="sm"
      title={title}
      description={description}
      footer={
        <>
          <Button variant="outline" disabled={pending} onClick={close}>
            Đóng
          </Button>
          <Button
            data-testid="dispute-submit"
            isLoading={pending}
            onClick={submit}
          >
            Gửi khiếu nại
          </Button>
        </>
      }
    >
      <FormItem
        label="Lý do khiếu nại"
        required
        status={error ? "error" : undefined}
        help={error}
      >
        <textarea
          data-testid="dispute-reason"
          rows={4}
          value={reason}
          disabled={pending}
          onChange={(e) => setReason(e.target.value)}
          className={textareaClass}
        />
      </FormItem>
    </Modal>
  );
}
