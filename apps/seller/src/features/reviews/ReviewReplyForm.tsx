"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { Alert } from "@fe-platform/ui/adapters/Alert";
import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";
import { useId, useState } from "react";

import { replyToReviewAction } from "./actions";
import { REPLY_MAX } from "./domain";

export function ReviewReplyForm({
  listingId,
  reviewId,
}: {
  listingId: string;
  reviewId: string;
}) {
  const id = useId();
  const toast = useToast();
  const [text, setText] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const body = text.trim();
    if (!body || pending) return;
    setError("");
    const result = await run(() =>
      replyToReviewAction(listingId, reviewId, body),
    );
    if (!result.ok) {
      setError("Chưa gửi được phản hồi. Vui lòng thử lại sau.");
    } else if (result.value.ok) {
      toast.success("Đã gửi phản hồi.");
    } else {
      setError(result.value.error);
    }
  }

  return (
    <form onSubmit={submit} className="space-y-2">
      <label
        htmlFor={id}
        className="block text-sm font-medium text-text-primary"
      >
        Phản hồi của shop
      </label>
      <textarea
        id={id}
        rows={2}
        value={text}
        maxLength={REPLY_MAX}
        disabled={pending}
        onChange={(e) => setText(e.target.value)}
        className="w-full rounded-lg border border-border-strong bg-surface-card p-2.5 text-sm text-text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-focus-ring disabled:opacity-50"
      />
      {error && <Alert type="error" title={error} />}
      <div className="flex flex-wrap items-center gap-3">
        <Button
          type="submit"
          variant="primary"
          size="sm"
          isLoading={pending}
          disabled={!text.trim() || pending}
        >
          Gửi phản hồi
        </Button>
        <p className="text-xs text-text-secondary">
          Sau khi gửi, bạn không thể sửa phản hồi.
        </p>
      </div>
    </form>
  );
}
