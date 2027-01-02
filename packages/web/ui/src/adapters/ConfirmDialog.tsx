"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { type ReactNode, useState } from "react";

import { Alert } from "./Alert";
import { Button } from "./Button";
import { Modal } from "./Modal";

const NO_ANSWER = "Chưa nhận được kết quả. Vui lòng thử lại.";

export type ConfirmResult = { ok: true } | { ok: false; error: string };

export interface ConfirmDialogProps {
  isOpen: boolean;
  onClose: () => void;
  title: string;
  consequence: string;
  facts?: { label: string; value: ReactNode }[];
  confirmText: string;
  cancelText?: string;
  tone?: "normal" | "danger";
  disabled?: boolean;
  children?: ReactNode;
  onConfirm: () => Promise<ConfirmResult>;
}

function isNextControlFlow(error: unknown): boolean {
  return (
    error instanceof Error &&
    "digest" in error &&
    String(error.digest).startsWith("NEXT_")
  );
}

export function ConfirmDialog({
  isOpen,
  onClose,
  title,
  consequence,
  facts = [],
  confirmText,
  cancelText = "Hủy",
  tone = "normal",
  disabled = false,
  children,
  onConfirm,
}: ConfirmDialogProps) {
  const [error, setError] = useState("");
  const { isRunning, run } = useAsyncAction();
  if (!isOpen && error) setError("");

  function close() {
    if (!isRunning) onClose();
  }

  async function confirm() {
    const ran = await run(async () => {
      setError("");
      try {
        return await onConfirm();
      } catch (thrown) {
        if (isNextControlFlow(thrown)) throw thrown;
        console.error("ConfirmDialog: the action threw", thrown);
        return { ok: false as const, error: NO_ANSWER };
      }
    });
    if (!ran.ok) return;
    if (ran.value.ok) onClose();
    else setError(ran.value.error);
  }

  return (
    <Modal
      isOpen={isOpen}
      onClose={close}
      title={title}
      description={consequence}
      size="sm"
      footer={
        <>
          <Button variant="secondary" disabled={isRunning} onClick={close}>
            {cancelText}
          </Button>
          <Button
            variant={tone === "danger" ? "danger" : "primary"}
            isLoading={isRunning}
            disabled={disabled || isRunning}
            onClick={confirm}
          >
            {confirmText}
          </Button>
        </>
      }
    >
      <fieldset disabled={isRunning} className="min-w-0 space-y-3">
        {facts.length > 0 && (
          <dl className="space-y-1 text-sm">
            {facts.map((fact) => (
              <div key={fact.label} className="flex justify-between gap-4">
                <dt className="text-text-secondary">{fact.label}</dt>
                <dd className="text-right font-semibold text-text-primary">
                  {fact.value}
                </dd>
              </div>
            ))}
          </dl>
        )}
        {children}
      </fieldset>
      {error && (
        <div className="mt-3">
          <Alert type="error" description={error} />
        </div>
      )}
    </Modal>
  );
}
