"use client";

import { unstable_rethrow } from "next/navigation";

import { FIELD_LIMITS } from "@fe-platform/contract/field-limits";
import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { Textarea } from "@fe-platform/ui/adapters/Textarea";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { askQuestionAction } from "./actions";

/**
 * Ask-the-shop box (`qa-ask-form`). The submit is disabled while the text is
 * empty or the request is pending; success shows a toast and clears the field,
 * failure shows an inline Alert.
 */
export function QAAskForm({ listingId }: { listingId: string }) {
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
        }
      } catch (thrown) {
        unstable_rethrow(thrown);

        const message = "Gửi câu hỏi thất bại.";
        setError(message);
      }
    });
  }

  return (
    <div
      id="qa-ask"
      data-testid="qa-ask-form"
      className="flex flex-col gap-3 sm:items-start"
    >
      <div className="w-full">
        <Textarea
          label="Câu hỏi của bạn"
          rows={3}
          limit={FIELD_LIMITS["engagement.question"].max}
          value={question}
          disabled={pending}
          onValueChange={setQuestion}
          placeholder="Đặt câu hỏi cho shop về sản phẩm này…"
        />
      </div>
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
