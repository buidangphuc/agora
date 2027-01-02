"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";
import { useId, useState } from "react";

import { loginPath } from "@fe-platform/session/return-url";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Link } from "@fe-platform/ui/adapters/Link";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { Select } from "@fe-platform/ui/adapters/Select";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import {
  REPORT_REASONS,
  moderationReasonText,
} from "@fe-platform/contract/views/moderation";
import { reportListingAction } from "./reportActions";

const LABEL = "Báo cáo tin đăng";

const REASONS = REPORT_REASONS.map((reason) => ({
  value: String(reason),
  label: moderationReasonText(reason),
}));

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
      reportListingAction(listingId, Number(reason), note),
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
              Hủy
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
          <Textarea
            id={`${id}-note`}
            label="Chi tiết (không bắt buộc)"
            limit={500}
            value={note}
            onValueChange={setNote}
          />
        </div>
      </Modal>
    </>
  );
}
