"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useId, useState } from "react";

import { loginPath } from "@/features/auth/domain/returnUrlShared";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { reportListingAction } from "./reportActions";

const LABEL = "Báo cáo tin đăng";

const REASONS = [
  { value: "prohibited_item", label: "Hàng cấm" },
  { value: "counterfeit", label: "Hàng giả" },
  { value: "scam", label: "Lừa đảo" },
  { value: "misleading", label: "Thông tin gây hiểu lầm" },
  { value: "inappropriate", label: "Nội dung không phù hợp" },
  { value: "other", label: "Khác" },
];

const linkClass =
  "inline-flex min-h-touch items-center text-sm text-text-secondary underline underline-offset-4 hover:text-text-primary";

/** Buyer "Báo cáo tin đăng" control: login link for a guest, else a dialog. */
export function ReportListingButton({
  listingId,
  loggedIn,
}: { listingId: string; loggedIn: boolean }) {
  const [open, setOpen] = useState(false);
  const [reason, setReason] = useState("");
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = useId();

  if (!loggedIn) {
    return (
      <span className="inline-flex min-h-touch items-center text-sm text-text-secondary">
        <Link href={loginPath(`/listing/${listingId}`)} variant="subtle">
          {LABEL}
        </Link>
      </span>
    );
  }

  function close() {
    if (pending) return;
    setOpen(false);
    setError("");
  }

  async function onSubmit() {
    if (pending) return;
    if (!reason) {
      setError("Vui lòng chọn lý do.");
      return;
    }
    setError("");
    const result = await run(() =>
      reportListingAction(listingId, reason, note),
    );
    if (!result.ok) return;
    const res = result.value;
    if (res.ok) {
      setOpen(false);
      setReason("");
      setNote("");
      toast.success(res.message);
    } else {
      setError(res.error);
    }
  }

  return (
    <>
      <button type="button" className={linkClass} onClick={() => setOpen(true)}>
        {LABEL}
      </button>
      <Modal
        isOpen={open}
        onClose={close}
        size="sm"
        title={LABEL}
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Huỷ
            </Button>
            <Button onClick={onSubmit} disabled={pending} isLoading={pending}>
              Gửi báo cáo
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          {error && <Alert type="error" description={error} />}
          <Select
            id={`${id}-reason`}
            label="Lý do"
            placeholder="Chọn lý do"
            options={REASONS}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
          <div className="space-y-1">
            <label htmlFor={`${id}-note`} className="text-sm font-medium">
              Chi tiết (không bắt buộc)
            </label>
            <textarea
              id={`${id}-note`}
              maxLength={500}
              value={note}
              onChange={(e) => setNote(e.target.value)}
              className="block w-full rounded-xl border border-border-strong px-4 py-3 text-sm"
              rows={3}
            />
            <p className="text-right text-xs text-text-muted">
              {note.length}/500
            </p>
          </div>
        </div>
      </Modal>
    </>
  );
}
