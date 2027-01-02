"use client";

import { labelOf } from "@fe-platform/contract/views/labels";
import { useState } from "react";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Select } from "@fe-platform/ui/adapters/Select";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { closeReportAction } from "./reportActions";

const MAX_NOTE = 500;
export function CloseReportDialog({
  reportId,
  isOpen,
  onClose,
}: {
  reportId: string;
  isOpen: boolean;
  onClose: () => void;
}) {
  const [outcome, setOutcome] = useState<"actioned" | "dismissed">("actioned");
  const [note, setNote] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  function close() {
    if (pending) return;
    setError("");
    setFieldError("");
    onClose();
  }

  async function onConfirm() {
    if (pending) return;
    setError("");
    if (!note.trim()) return setFieldError("Vui lòng nhập ghi chú xử lý.");
    setFieldError("");
    const result = await run(() =>
      closeReportAction(reportId, outcome, note.trim()),
    );
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      toast.success(res.message);
      onClose();
    } else {
      setError(res.error);
    }
  }

  const id = `close-report-${reportId}`;
  return (
    <Modal
      isOpen={isOpen}
      onClose={close}
      size="sm"
      title="Đóng báo cáo"
      footer={
        <>
          <Button variant="outline" onClick={close} disabled={pending}>
            Hủy
          </Button>
          <Button onClick={onConfirm} isLoading={pending} disabled={pending}>
            Xác nhận
          </Button>
        </>
      }
    >
      <div className="space-y-3">
        <Select
          id={`${id}-outcome`}
          label="Kết quả"
          value={outcome}
          onChange={(e) =>
            setOutcome(e.target.value as "actioned" | "dismissed")
          }
          options={[
            { value: "actioned", label: labelOf("reportStatus", "ACTIONED") },
            {
              value: "dismissed",
              label: labelOf("reportStatus", "DISMISSED"),
            },
          ]}
        />
        <Textarea
          id={`${id}-note`}
          label="Ghi chú xử lý (tối đa 500 ký tự)"
          value={note}
          limit={MAX_NOTE}
          onValueChange={setNote}
        />
        {fieldError ? (
          <p className="text-sm text-danger">{fieldError}</p>
        ) : null}
        {error ? <Alert type="error" description={error} /> : null}
      </div>
    </Modal>
  );
}
