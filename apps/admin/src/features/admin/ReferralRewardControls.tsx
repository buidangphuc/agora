"use client";

import { useState } from "react";

import type { RewardDecision } from "@/lib/gateway/referralRewards";
import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import {
  REWARD_NOTE_MAX,
  rewardNoteError,
} from "./domain/referralRewardParams";
import { resolveReferralRewardAction } from "./referralRewardActions";

const TEXT: Record<
  RewardDecision,
  { title: string; description: string; confirm: string }
> = {
  RELEASE: {
    title: "Trả thưởng giới thiệu",
    description:
      "Thưởng được trả cho người mời ở lượt kế tiếp, theo giới hạn mỗi ngày.",
    confirm: "Xác nhận trả thưởng",
  },
  VOID: {
    title: "Hủy thưởng giới thiệu",
    description:
      "Người mời không nhận thưởng này, kể cả khi người được mời mua thêm. Thao tác không hoàn tác được.",
    confirm: "Xác nhận hủy thưởng",
  },
};

export function ReferralRewardControls({ rewardId }: { rewardId: string }) {
  const [decision, setDecision] = useState<RewardDecision>("RELEASE");
  const [isOpen, setOpen] = useState(false);
  const [note, setNote] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();
  const id = `reward-${rewardId}`;
  const text = TEXT[decision];

  function show(next: RewardDecision) {
    setDecision(next);
    setNote("");
    setFieldError("");
    setError("");
    setOpen(true);
  }

  function close() {
    if (!pending) setOpen(false);
  }

  async function confirm() {
    if (pending) return;
    setError("");
    const refusal = rewardNoteError(note);
    setFieldError(refusal ?? "");
    if (refusal) return;
    const result = await run(() =>
      resolveReferralRewardAction(rewardId, decision, note.trim()),
    );
    if (!result.ok) return;
    if (result.value.ok) {
      setOpen(false);
      toast.success(result.value.message);
    } else {
      setError(result.value.error);
    }
  }

  return (
    <>
      <div className="flex gap-2">
        <Button size="sm" onClick={() => show("RELEASE")}>
          Trả thưởng
        </Button>
        <Button size="sm" variant="outline" onClick={() => show("VOID")}>
          Hủy thưởng
        </Button>
      </div>
      <Modal
        isOpen={isOpen}
        onClose={close}
        size="sm"
        title={text.title}
        description={text.description}
        footer={
          <>
            <Button variant="outline" onClick={close} disabled={pending}>
              Đóng
            </Button>
            <Button
              variant={decision === "VOID" ? "danger" : "primary"}
              onClick={confirm}
              isLoading={pending}
              disabled={pending}
            >
              {text.confirm}
            </Button>
          </>
        }
      >
        <div className="space-y-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={`${id}-note`} className="text-xs">
              Ghi chú (tối đa 500 ký tự, không ghi thông tin cá nhân)
            </label>
            <textarea
              id={`${id}-note`}
              value={note}
              maxLength={REWARD_NOTE_MAX}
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
    </>
  );
}
