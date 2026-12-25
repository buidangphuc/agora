"use client";

import { useState } from "react";

import type { CodFlagOutcomeName } from "@/lib/gateway/codFlags";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { resolveCodFlagAction } from "./codFlagActions";
import { COD_FLAG_NOTE_MAX, codFlagNoteError } from "./domain/codFlagParams";

const DIALOGS: Record<
  CodFlagOutcomeName,
  { title: string; description: string }
> = {
  DISMISSED: {
    title: "Bỏ qua cảnh báo",
    description:
      "Số đơn được đếm lại từ đầu. Tài khoản người bán không thay đổi.",
  },
  ACTIONED: {
    title: "Đánh dấu đã xử lý",
    description:
      "Chỉ đóng cảnh báo. Hạn chế, tạm khóa hoặc cấm tài khoản ở trang Người dùng.",
  },
};

export function CodFlagRowControls({ flagId }: { flagId: string }) {
  const [outcome, setOutcome] = useState<CodFlagOutcomeName | null>(null);
  const [note, setNote] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `cod-flag-${flagId}`;

  function show(next: CodFlagOutcomeName) {
    setNote("");
    setFieldError("");
    setError("");
    setOutcome(next);
  }

  function close() {
    if (!pending) setOutcome(null);
  }

  async function submit() {
    if (pending || !outcome) return;
    const invalid = codFlagNoteError(note);
    setFieldError(invalid ?? "");
    setError("");
    if (invalid) return;
    const result = await run(() => resolveCodFlagAction(flagId, outcome, note));
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setOutcome(null);
      toast.success(res.message);
    } else if (res.handled) {
      setOutcome(null);
      toast.error(res.error);
    } else {
      setError(res.error);
    }
  }

  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={() => show("ACTIONED")}>
          Đã xử lý
        </Button>
        <Button size="sm" variant="outline" onClick={() => show("DISMISSED")}>
          Bỏ qua
        </Button>
      </div>
      {outcome ? (
        <Modal
          isOpen
          onClose={close}
          size="sm"
          title={DIALOGS[outcome].title}
          description={DIALOGS[outcome].description}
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
                maxLength={COD_FLAG_NOTE_MAX}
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
