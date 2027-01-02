"use client";

import { unstable_rethrow } from "next/navigation";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { answerQuestionAction } from "./actions";

/**
 * Shop reply to one question: a toggle (`qa-answer-toggle`) that opens a textarea.
 * Submit is disabled when empty or pending; success toasts and closes, failure
 * shows an inline Alert.
 */
export function QAAnswerForm({
  listingId,
  questionId,
}: {
  listingId: string;
  questionId: string;
}) {
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  const action = useAsyncAction();
  const pending = action.isRunning;

  if (!open) {
    return (
      <Button
        data-testid="qa-answer-toggle"
        variant="ghost"
        size="sm"
        onClick={() => setOpen(true)}
      >
        + Trả lời (Shop)
      </Button>
    );
  }

  async function submit() {
    const answer = text.trim();
    if (!answer || pending) return;
    setError("");
    await action.run(async () => {
      try {
        const res = await answerQuestionAction(listingId, questionId, answer);
        if (res.ok) {
          setText("");
          setOpen(false);
          toast.success("Đã gửi câu trả lời!");
        } else {
          setError(res.error);
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        const message = "Gửi câu trả lời thất bại.";
        setError(message);
      }
    });
  }

  return (
    <div className="space-y-3">
      <Textarea
        label="Nội dung trả lời"
        rows={2}
        limit={FIELD_LIMITS["engagement.answer"].max}
        value={text}
        disabled={pending}
        onValueChange={setText}
        placeholder="Nhập câu trả lời của shop…"
      />
      {error && <Alert type="error" title={error} />}
      <div className="flex flex-wrap gap-3">
        <Button
          variant="primary"
          size="sm"
          isLoading={pending}
          disabled={!text.trim() || pending}
          onClick={submit}
        >
          Gửi trả lời
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={pending}
          onClick={() => setOpen(false)}
        >
          Hủy
        </Button>
      </div>
    </div>
  );
}
