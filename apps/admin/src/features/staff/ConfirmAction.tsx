"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Modal } from "@fe-platform/ui/adapters/Modal";
import { useState } from "react";

import type { StaffActionResult } from "./actions";

export const signInAgain = (people: number) =>
  `${people} người sẽ phải đăng nhập lại.`;

export function ConfirmAction<T>({
  label,
  description,
  confirmLabel,
  danger = false,
  onConfirm,
  onDone,
  testId,
}: {
  label: string;
  description: string;
  confirmLabel: string;
  danger?: boolean;
  onConfirm: () => Promise<StaffActionResult<T>>;
  onDone?: (data: T) => void;
  testId?: string;
}) {
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const variant = danger ? "danger" : "primary";

  function close() {
    if (pending) return;
    setError("");
    setOpen(false);
  }

  async function confirm() {
    if (pending) return;
    setError("");
    const ran = await run(onConfirm);
    if (!ran.ok) return;
    if (!ran.value.ok) {
      setError(ran.value.error);
      return;
    }
    setOpen(false);
    onDone?.(ran.value.data);
  }

  return (
    <>
      <Button
        type="button"
        variant={danger ? "danger" : "secondary"}
        onClick={() => setOpen(true)}
        data-testid={testId}
      >
        {label}
      </Button>
      <Modal
        isOpen={open}
        onClose={close}
        title={label}
        description={description}
        footer={
          <>
            <Button
              type="button"
              variant="secondary"
              onClick={close}
              disabled={pending}
            >
              Quay lại
            </Button>
            <Button
              type="button"
              variant={variant}
              onClick={confirm}
              isLoading={pending}
              disabled={pending}
            >
              {confirmLabel}
            </Button>
          </>
        }
      >
        {error ? <Alert type="error" description={error} /> : null}
      </Modal>
    </>
  );
}
