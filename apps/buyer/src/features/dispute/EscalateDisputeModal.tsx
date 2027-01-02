"use client";

import { unstable_rethrow } from "next/navigation";

import { GENERIC_ERROR_MESSAGE } from "@/lib/action-result";
import { useAsyncAction } from "@fe-platform/ui";
import React, { useId, useRef, useState } from "react";

import { PictureField, unsentPictureText } from "@/components/PictureField";
import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { DisputeReason } from "@fe-platform/contract/platform/engagement/v1/engagement_pb";
import { labelOf } from "@fe-platform/contract/views/labels";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { type Reason, ReasonField } from "@fe-platform/ui/adapters/ReasonField";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { createDisputeAction } from "./actions";

const CODES = Object.keys(DisputeReason)
  .filter((code) => Number.isNaN(Number(code)) && code !== "UNSPECIFIED")
  .map((code) => ({
    value: code,
    label: labelOf("disputeReason", code),
  }));

export function EscalateDisputeModal({
  isOpen,
  onClose,
  orderId,
  returnId,
  title = "Khiếu nại lên Agora",
  description = "Mô tả vì sao bạn không đồng ý với quyết định của người bán.",
}: {
  isOpen: boolean;
  onClose: () => void;
  orderId: string;
  returnId: string;
  title?: string;
  description?: string;
}) {
  const toast = useToast();
  const formId = useId();
  const form = useRef<HTMLFormElement>(null);
  const [reason, setReason] = useState<Reason>({ code: "", note: "" });
  const [evidence, setEvidence] = useState<string[]>([]);
  const [wrong, setWrong] = useState({ code: "", note: "" });
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  function close() {
    if (!pending) onClose();
  }

  function submit(e: React.FormEvent) {
    e.preventDefault();
    if (pending) return;
    const note = reason.note.trim();
    const missing = {
      code: reason.code ? "" : "Vui lòng chọn lý do.",
      note:
        reason.code === "OTHER" && !note
          ? "Nhập mô tả khi chọn lý do khác."
          : "",
    };
    setWrong(missing);
    const unsent = unsentPictureText(form.current);
    setError(unsent);
    if (missing.code || missing.note || unsent) return;
    void run(async () => {
      try {
        const res = await createDisputeAction({
          orderId,
          returnId,
          reasonCode: reason.code,
          reason: note,
          evidenceKeys: evidence,
        });
        if (res.ok) {
          toast.success("Đã gửi khiếu nại lên Agora.");
          onClose();
        } else {
          setError(res.error);
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        setError(GENERIC_ERROR_MESSAGE);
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
            type="submit"
            form={formId}
            isLoading={pending}
          >
            Gửi khiếu nại
          </Button>
        </>
      }
    >
      <form
        ref={form}
        id={formId}
        onSubmit={submit}
        noValidate
        className="space-y-3"
      >
        <ReasonField
          codes={CODES}
          label="Lý do khiếu nại"
          noteLabel="Mô tả"
          noteLimit={FIELD_LIMITS["engagement.dispute_reason"].max}
          value={reason}
          onValueChange={setReason}
          error={wrong.code || undefined}
          noteError={wrong.note || undefined}
          disabled={pending}
        />
        <PictureField
          purpose="DISPUTE_EVIDENCE"
          label="Ảnh bằng chứng (tùy chọn)"
          disabled={pending}
          onChange={setEvidence}
        />
        {error && <Alert type="error" title={error} />}
      </form>
    </Modal>
  );
}
