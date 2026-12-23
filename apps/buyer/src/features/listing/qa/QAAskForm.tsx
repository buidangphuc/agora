"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useId, useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { askQuestionAction } from "./actions";

/**
 * Ask-the-shop box (`qa-ask-form`). The submit is disabled while the text is
 * empty or the request is pending; success shows a toast and clears the field,
 * failure shows an error toast plus an inline Alert.
 */
export function QAAskForm({ listingId }: { listingId: string }) {
  const textId = useId();
  const toast = useToast();
  const [question, setQuestion] = useState("");
  const [error, setError] = useState("");
  const action = useAsyncAction();
  const pending = action.isRunning;

  async function ask() {
    const text = question.trim();
    if (!text || pending) return;
    setError("");
    await action.run(async () => {
      try {
        const res = await askQuestionAction(listingId, text);
        if (res.ok) {
          setQuestion("");
          toast.success("Đã gửi câu hỏi tới shop!");
        } else {
          setError(res.error);
          toast.error(res.error);
        }
      } catch {
        const message = "Gửi câu hỏi thất bại.";
        setError(message);
        toast.error(message);
      }
    });
  }

  return (
    <div
      id="qa-ask"
      data-testid="qa-ask-form"
      className="flex flex-col gap-3 sm:items-start"
    >
      <label htmlFor={textId} className="sr-only">
        Câu hỏi của bạn
      </label>
      <textarea
        id={textId}
        rows={3}
        value={question}
        disabled={pending}
        onChange={(e) => setQuestion(e.target.value)}
        placeholder="Đặt câu hỏi cho shop về sản phẩm này…"
        className="block min-h-touch w-full rounded-xl border border-border-strong bg-surface-card px-4 py-3 text-base text-text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring disabled:opacity-50"
      />
      {error && (
        <div className="w-full">
          <Alert type="error" title={error} />
        </div>
      )}
      <Button
        variant="primary"
        size="md"
        fullWidth="mobile"
        isLoading={pending}
        disabled={!question.trim() || pending}
        onClick={ask}
      >
        Đặt câu hỏi cho Shop
      </Button>
    </div>
  );
}
