"use client";

import { useAsyncAction } from "@fe-platform/ui";
import { useState } from "react";

import type { ReviewItemView } from "@/lib/gateway/eval";

import { Button } from "@fe-platform/ui/adapters/Button";
import { useToast } from "@fe-platform/ui/adapters/ToastProvider";

import { resolveReviewItemAction } from "./reviewItemActions";

export function ReviewItemControls({
  item,
  onResolved,
}: {
  item: ReviewItemView;
  onResolved: (id: string) => void;
}) {
  const [rejecting, setRejecting] = useState(false);
  const [reason, setReason] = useState("");
  const [error, setError] = useState("");
  const { isRunning: pending, run } = useAsyncAction();
  const toast = useToast();

  async function resolve(verdict: "pass" | "fail") {
    if (pending) return;
    if (verdict === "fail" && !reason.trim()) {
      setError("Cần nhập lý do");
      return;
    }
    setError("");
    const ran = await run(() =>
      resolveReviewItemAction(
        item.itemId,
        verdict,
        verdict === "fail" ? reason : "",
      ),
    );
    if (!ran.ok) return;
    const res = ran.value;
    if (res.ok) {
      toast.success(res.message);
      onResolved(item.itemId);
    } else if (verdict === "fail") {
      setError(res.error);
    } else {
      toast.error(res.error);
    }
  }

  return (
    <div className="space-y-2">
      <div className="flex gap-2">
        <Button size="sm" onClick={() => resolve("pass")} disabled={pending}>
          Duyệt
        </Button>
        <Button
          size="sm"
          variant="outline"
          onClick={() => setRejecting(true)}
          disabled={pending}
        >
          Từ chối
        </Button>
      </div>
      {rejecting ? (
        <div className="space-y-2">
          <label className="block text-sm" htmlFor={`reason-${item.itemId}`}>
            Lý do
          </label>
          <textarea
            id={`reason-${item.itemId}`}
            className="w-full rounded-md border border-border-strong bg-surface-card px-3 py-1.5 text-sm text-text-primary"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
          />
          {error ? (
            <p role="alert" className="text-sm text-text-secondary">
              {error}
            </p>
          ) : null}
          <Button
            size="sm"
            variant="danger"
            onClick={() => resolve("fail")}
            disabled={pending}
          >
            Xác nhận
          </Button>
        </div>
      ) : null}
    </div>
  );
}
